<?php

namespace App;

use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Illuminate\Support\Str;
use Illuminate\View\View;

final class PortalController
{
    public function __construct(private readonly BidClient $api) {}

    private function copy(string $language): array
    {
        return require lang_path($language.'/portal.php');
    }

    private function actor(Request $request): array
    {
        return $request->session()->get('actor', []);
    }

    private function code(Request $request): ?string
    {
        return $request->session()->get('access_code');
    }

    public function login(Request $request, string $language): RedirectResponse
    {
        $validated = $request->validate([
            'access_code' => ['required', 'string', 'min:24', 'max:256'],
            'tender' => ['sometimes', 'required', 'string', 'regex:/\A[a-z0-9-]{1,48}\z/'],
        ]);
        [$status, $actor] = $this->api->send('GET', '/v1/session', $validated['access_code']);
        if ($status !== 200) {
            return back()->with('notice', $status === 401 ? 'invalid_code' : 'unavailable');
        }
        $request->session()->regenerate();
        $request->session()->put(['access_code' => $validated['access_code'], 'actor' => $actor]);
        return redirect()->route('room', ['language' => $language, 'tender' => $validated['tender'] ?? 'atlas-2026']);
    }

    public function logout(Request $request, string $language): RedirectResponse
    {
        $request->session()->invalidate();
        $request->session()->regenerateToken();
        return redirect()->route('room', ['language' => $language]);
    }

    public function index(Request $request, string $language): View|Response
    {
        return $this->workspace($request, $language);
    }

    public function submit(Request $request, string $language, string $tender): RedirectResponse
    {
        abort_unless(($this->actor($request)['role'] ?? '') === 'bidder', 403);
        $validated = $request->validate([
            'amount' => ['required', 'string', 'regex:/\A[0-9]{1,9}(?:[.,][0-9]{1,2})?\z/'],
            'lead_days' => ['required', 'integer', 'min:1', 'max:365'],
            'summary' => ['required', 'string', 'min:10', 'max:1200'],
        ]);
        $parts = explode('.', str_replace(',', '.', $validated['amount']), 2);
        $minor = ((int) $parts[0] * 100) + (int) str_pad($parts[1] ?? '', 2, '0');
        $requestId = $request->session()->get('proposal.'.$tender);
        if (!is_string($requestId)) {
            $requestId = (string) Str::uuid();
            $request->session()->put('proposal.'.$tender, $requestId);
        }
        [$status, $result] = $this->api->send('POST', "/v1/tenders/{$tender}/bids", $this->code($request), [
            'request_id' => $requestId,
            'amount_minor' => $minor,
            'lead_days' => (int) $validated['lead_days'],
            'summary' => $validated['summary'],
        ]);

        return redirect()->route('room', ['language' => $language, 'tender' => $tender])
            ->with('notice', in_array($status, [200, 201], true) ? 'received' : ($result['error'] ?? 'unavailable'));
    }

    public function review(Request $request, string $language, string $tender): View|Response
    {
        abort_unless(($this->actor($request)['role'] ?? '') === 'reviewer', 403);
        [$status, $result] = $this->api->send('GET', "/v1/tenders/{$tender}/review", $this->code($request));
        return $this->workspace($request, $language, $tender, $status === 200 ? $result : null,
            $status === 200 ? null : ($result['error'] ?? 'unavailable'));
    }

    private function workspace(Request $request, string $language, ?string $explicit = null, ?array $proposals = null, ?string $reviewError = null): View|Response
    {
        [$status, $tenders] = $this->api->send('GET', '/v1/tenders');
        $copy = $this->copy($language);
        if ($status !== 200) {
            return response()->view('unavailable', compact('language', 'copy'), 503);
        }
        $selectedId = $explicit ?? $request->query('tender', 'atlas-2026');
        $selected = collect($tenders)->first(fn (array $tender) => $tender['id'] === $selectedId);
        abort_unless($selected, 404);
        $actor = $this->actor($request);
        $receipt = null;
        if (($actor['role'] ?? '') === 'bidder') {
            [$receiptStatus, $result] = $this->api->send('GET', "/v1/tenders/{$selected['id']}/receipt", $this->code($request));
            if ($receiptStatus === 200) {
                $receipt = $result ?: null;
            } else {
                $reviewError = $result['error'] ?? 'unavailable';
            }
        }
        $localTime = fn (string $value) => (new DateTimeImmutable($value))
            ->setTimezone(new DateTimeZone('Europe/Istanbul'))
            ->format($language === 'tr' ? 'd.m.Y H:i' : 'j M Y · H:i');
        return view('room', compact('language', 'copy', 'tenders', 'selected', 'actor', 'receipt', 'proposals', 'reviewError', 'localTime'));
    }
}
