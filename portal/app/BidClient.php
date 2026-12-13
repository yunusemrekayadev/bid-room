<?php

namespace App;

use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\Http;

final class BidClient
{
    public function send(string $method, string $path, ?string $code = null, array $body = []): array
    {
        $client = Http::baseUrl(config('services.bid_api.url'))->acceptJson()->connectTimeout(2)->timeout(7);
        if ($code !== null) {
            $client = $client->withToken($code);
        }

        try {
            $response = $client->send($method, $path, $method === 'POST' ? ['json' => $body] : []);
        } catch (ConnectionException) {
            return [503, ['error' => 'unavailable']];
        }

        return [$response->status(), $response->json() ?? []];
    }
}
