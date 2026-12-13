<?php

use App\PortalController;
use Illuminate\Support\Facades\Route;

Route::get('/', fn () => redirect()->route('room', ['language' => 'en']));

Route::prefix('{language}')->where(['language' => 'en|tr'])->group(function (): void {
    Route::get('/', [PortalController::class, 'index'])->name('room');
    Route::post('/session', [PortalController::class, 'login'])->middleware('throttle:30,1')->name('session');
    Route::post('/logout', [PortalController::class, 'logout'])->name('logout');
    Route::post('/tenders/{tender}/bid', [PortalController::class, 'submit'])->where('tender', '[a-z0-9-]{1,48}')->name('bid');
    Route::post('/tenders/{tender}/review', [PortalController::class, 'review'])->where('tender', '[a-z0-9-]{1,48}')->name('review');
});
