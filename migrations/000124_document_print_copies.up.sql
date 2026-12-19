-- Label pasien dan tiket antrean (B2): satu cetak bisa berisi beberapa salinan
-- label. Jumlah salinan dicatat; cetak lama dianggap satu salinan.
ALTER TABLE audit.document_prints ADD COLUMN copies smallint NOT NULL DEFAULT 1 CHECK (copies BETWEEN 1 AND 20);
