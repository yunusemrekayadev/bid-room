INSERT INTO tender (id, title_en, title_tr, description_en, description_tr, closes_at)
VALUES
    ('atlas-2026', 'Archive storage fit-out', 'Arşiv depolama kurulumu',
     'Supply and install modular shelving for a municipal archive. Quote the total project cost and calendar days to delivery.',
     'Belediye arşivi için modüler raf tedariki ve kurulumu. Projenin toplam bedelini ve takvim günü olarak teslim süresini belirtin.',
     clock_timestamp() + interval '7 days'),
    ('reading-2026', 'Reading room lighting', 'Okuma salonu aydınlatması',
     'Replace the reading room lighting with dimmable fixtures. Include installation in the quoted price.',
     'Okuma salonu aydınlatmasını kısılabilir armatürlerle yenileyin. Teklif bedeline kurulumu dahil edin.',
     clock_timestamp() + interval '11 days'),
    ('print-2026', 'Print services framework', 'Baskı hizmetleri çerçeve alımı',
     'A completed demonstration tender for printed visitor materials.',
     'Ziyaretçi basılı materyalleri için tamamlanmış bir örnek ihale.',
     clock_timestamp() - interval '2 days')
ON CONFLICT DO NOTHING;
