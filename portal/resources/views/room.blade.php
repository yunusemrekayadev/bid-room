@extends('layout')
@section('content')
@php
    $role = $actor['role'] ?? null;
    $notice = $reviewError ?? session('notice');
@endphp
<main class="shell">
    <section class="hero" aria-labelledby="title">
        <div>
            <h1 id="title">{{ $copy['title'] }}</h1>
            <p>{{ $copy['intro'] }}</p>
        </div>
        @if ($role)
            <form class="current-user" method="post" action="{{ route('logout', ['language' => $language]) }}">
                @csrf
                <div><span>{{ $copy['session_role'] }}</span><strong>{{ $copy['actors'][$actor['id']] }} · {{ $copy[$role] }}</strong></div>
                <button class="secondary" type="submit">{{ $copy['sign_out'] }}</button>
            </form>
        @endif
    </section>

    @if ($notice)
        <p class="notice {{ $notice === 'received' ? 'success' : '' }}" role="status">{{ $copy[$notice] ?? $copy['unavailable'] }}</p>
    @elseif ($errors->any())
        <p class="notice" role="alert">{{ $copy['validation'] }}</p>
    @endif

    <div class="workspace">
        <section class="panel navigation" aria-labelledby="tenders-title">
            <div class="panel-head"><h2 id="tenders-title">{{ $copy['tenders'] }}</h2><span class="count">{{ count($tenders) }}</span></div>
            <ul class="tenders">
                @foreach ($tenders as $tender)
                <li>
                    <a href="{{ route('room', ['language' => $language, 'tender' => $tender['id']]) }}" @if ($tender['id'] === $selected['id']) aria-current="page" @endif>
                        <strong>{{ $tender['title_'.$language] }}</strong>
                        <span class="tender-meta"><span class="status" data-state="{{ $tender['open'] ? 'open' : 'closed' }}">{{ $copy[$tender['open'] ? 'open' : 'closed'] }}</span><time datetime="{{ $tender['closes_at'] }}">{{ $localTime($tender['closes_at']) }}</time></span>
                    </a>
                </li>
                @endforeach
            </ul>
        </section>

        <div class="main-column">
            <section class="panel brief" aria-labelledby="tender-detail">
                <div class="brief-head">
                    <div><span class="section-label">{{ $copy['details'] }}</span><h2 id="tender-detail" tabindex="-1">{{ $selected['title_'.$language] }}</h2></div>
                    <span class="status" data-state="{{ $selected['open'] ? 'open' : 'closed' }}">{{ $copy[$selected['open'] ? 'open' : 'closed'] }}</span>
                </div>
                <p>{{ $selected['description_'.$language] }}</p>
                <div class="deadline">
                    <svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
                    <div><span>{{ $copy['deadline'] }}</span><strong><time datetime="{{ $selected['closes_at'] }}">{{ $localTime($selected['closes_at']) }}</time></strong></div>
                    <span class="timezone">{{ $copy['timezone'] }}</span>
                </div>
            </section>

            @if (!$role)
                <section class="panel sheet" aria-labelledby="access-title">
                    <div class="sheet-heading"><h2 id="access-title">{{ $copy['sign_in'] }}</h2><p>{{ $copy['access_hint'] }}</p></div>
                    <form class="signin" method="post" action="{{ route('session', ['language' => $language]) }}">
                        @csrf
                        <input type="hidden" name="tender" value="{{ $selected['id'] }}">
                        <label><span>{{ $copy['access_code'] }}</span><input type="password" name="access_code" required maxlength="256" autocomplete="current-password"></label>
                        <button class="primary" type="submit">{{ $copy['sign_in'] }}</button>
                    </form>
                </section>
            @elseif ($role === 'bidder' && $receipt)
                <section class="panel sheet receipt" aria-labelledby="receipt-title">
                    <div class="sheet-heading"><h2 id="receipt-title">{{ $copy['received_title'] }}</h2></div>
                    <dl>
                        <div><dt>{{ $copy['receipt'] }}</dt><dd><code>{{ $receipt['id'] }}</code></dd></div>
                        <div><dt>{{ $copy['received_at'] }}</dt><dd><time datetime="{{ $receipt['received_at'] }}">{{ $localTime($receipt['received_at']) }}</time></dd></div>
                    </dl>
                </section>
            @elseif ($role === 'bidder' && $selected['open'] && !$reviewError)
                <section class="panel sheet" aria-labelledby="form-title">
                    <div class="sheet-heading"><h2 id="form-title">{{ $copy['form'] }}</h2><p>{{ $copy['submit_note'] }}</p></div>
                    <form class="bid-form" method="post" action="{{ route('bid', ['language' => $language, 'tender' => $selected['id']]) }}">
                        @csrf
                        <label><span>{{ $copy['quote'] }}</span><input inputmode="decimal" name="amount" required maxlength="12" placeholder="0.00"></label>
                        <label><span>{{ $copy['days'] }}</span><input type="number" name="lead_days" required min="1" max="365"></label>
                        <label class="wide"><span>{{ $copy['summary'] }}</span><textarea name="summary" required rows="3" minlength="10" maxlength="1200"></textarea></label>
                        <button class="primary"> {{ $copy['submit'] }} <span aria-hidden="true">↗</span></button>
                    </form>
                </section>
            @elseif ($role === 'reviewer' && !$selected['open'])
                <section class="panel sheet" aria-labelledby="review-title">
                    <div class="sheet-heading"><h2 id="review-title">{{ $copy['review'] }}</h2><p>{{ $copy['review_hint'] }}</p></div>
                    @if ($proposals === null)
                        <form method="post" action="{{ route('review', ['language' => $language, 'tender' => $selected['id']]) }}">
                            @csrf
                            <button class="primary">{{ $copy['open_review'] }}</button>
                        </form>
                    @elseif (!$proposals)
                        <p class="empty">{{ $copy['empty_review'] }}</p>
                    @else
                        <ul class="proposals">
                            @foreach ($proposals as $proposal)
                                <li>
                                    <h3>{{ $copy['actors'][$proposal['bidder']] }}</h3>
                                    <dl><div><dt>{{ $copy['amount'] }}</dt><dd>{{ number_format(intdiv($proposal['amount_minor'], 100), 0, '', $language === 'tr' ? '.' : ',') }}{{ $language === 'tr' ? ',' : '.' }}{{ str_pad((string) ($proposal['amount_minor'] % 100), 2, '0', STR_PAD_LEFT) }} TRY</dd></div>
                                    <div><dt>{{ $copy['days'] }}</dt><dd>{{ $proposal['lead_days'] }}</dd></div>
                                    <div><dt>{{ $copy['received_at'] }}</dt><dd><time datetime="{{ $proposal['received_at'] }}">{{ $localTime($proposal['received_at']) }}</time></dd></div></dl>
                                    <p>{{ $proposal['summary'] }}</p>
                                </li>
                            @endforeach
                        </ul>
                    @endif
                </section>
            @elseif ($role === 'reviewer')
                <section class="panel sheet" aria-labelledby="locked-title">
                    <div class="sheet-heading"><h2 id="locked-title">{{ $copy['sealed_title'] }}</h2><p>{{ $copy['sealed_info'] }}</p></div>
                </section>
            @else
                <section class="panel sheet"><p>{{ $copy['deadline_passed'] }}</p></section>
            @endif
        </div>
    </div>
</main>
@endsection
