<!doctype html>
<html lang="{{ $language }}">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="theme-color" content="#142637">
    <title>Bid Room · {{ $copy['title'] }}</title>
    <link rel="icon" href="/mark.svg" type="image/svg+xml">
    <link rel="stylesheet" href="/style.css">
</head>
<body>
<a class="skip" href="#tender-detail">{{ $copy['skip'] }}</a>
<header class="topbar">
    <div class="shell bar">
        <a class="brand" href="{{ route('room', ['language' => $language]) }}"><img src="/mark.svg" width="36" height="36" alt="">Bid<strong>Room</strong></a>
        <div class="bar-right">
            <span class="demo">{{ $copy['demo'] }}</span>
            <nav class="language" aria-label="Language / Dil">
            @foreach (['en' => 'English', 'tr' => 'Türkçe'] as $code => $name)
                <a lang="{{ $code }}" aria-label="{{ $name }}" aria-current="{{ $language === $code ? 'page' : 'false' }}" href="{{ route('room', ['language' => $code, 'tender' => $selected['id'] ?? 'atlas-2026']) }}">{{ strtoupper($code) }}</a>
            @endforeach
            </nav>
        </div>
    </div>
</header>
@yield('content')
</body>
</html>
