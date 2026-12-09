-- Notificações push no navegador (Web Push / VAPID): uma linha por aparelho/navegador inscrito.
CREATE TABLE push_subscriptions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint     text NOT NULL UNIQUE CHECK (endpoint ~ '^https://' AND length(endpoint) <= 1000),
    p256dh       text NOT NULL CHECK (length(p256dh) BETWEEN 40 AND 200),
    auth         text NOT NULL CHECK (length(auth) BETWEEN 10 AND 100),
    user_agent   text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);
CREATE INDEX push_subscriptions_user ON push_subscriptions(user_id);

-- Galeria: fotos extras do animal (a principal continua em pets.photo_key).
CREATE TABLE pet_photos (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id     uuid NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
    photo_key  text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX pet_photos_pet ON pet_photos(pet_id, created_at);

-- Carteira de saúde: dados fixos do animal...
CREATE TABLE pet_health (
    pet_id       uuid PRIMARY KEY REFERENCES pets(id) ON DELETE CASCADE,
    neutered     boolean,                       -- castrado (NULL = não informado)
    neutered_on  date,
    microchip    text NOT NULL DEFAULT '' CHECK (length(microchip) <= 40),
    allergies    text NOT NULL DEFAULT '' CHECK (length(allergies) <= 1000),
    conditions   text NOT NULL DEFAULT '' CHECK (length(conditions) <= 1000),  -- doenças crônicas
    medications  text NOT NULL DEFAULT '' CHECK (length(medications) <= 1000), -- uso contínuo
    weight_kg    numeric(5,2) CHECK (weight_kg > 0 AND weight_kg < 200),
    vet_name     text NOT NULL DEFAULT '' CHECK (length(vet_name) <= 120),
    vet_phone    text,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- ...e o histórico de vacinas, vermífugos, antipulgas, exames e consultas, com próxima dose.
CREATE TABLE pet_health_records (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id      uuid NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('VACCINE','DEWORMER','ANTIPARASITIC','EXAM','VISIT','OTHER')),
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    applied_on  date NOT NULL,
    next_due_on date CHECK (next_due_on IS NULL OR next_due_on >= applied_on),
    vet_name    text NOT NULL DEFAULT '' CHECK (length(vet_name) <= 120),
    notes       text NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX pet_health_records_pet ON pet_health_records(pet_id, applied_on DESC);
CREATE INDEX pet_health_records_due ON pet_health_records(next_due_on) WHERE next_due_on IS NOT NULL;
