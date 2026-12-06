-- Relato do tutor ao marcar o animal como perdido (como, onde e quando se perdeu).
-- lost_report_public: se o relato aparece na página pública da tag para quem encontrar o animal.
ALTER TABLE pets
    ADD COLUMN lost_report        text    NOT NULL DEFAULT '',
    ADD COLUMN lost_report_public boolean NOT NULL DEFAULT true;
