-- Idempotent : rejoué à chaque démarrage. Passer à de vraies migrations au premier changement
-- de colonne sur des données réelles.
CREATE TABLE IF NOT EXISTS users (
    id            bigserial PRIMARY KEY,
    username      text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    is_admin      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS spaces (
    id       bigserial PRIMARY KEY,
    kind     text NOT NULL CHECK (kind IN ('files', 'photos')), -- 'photos' : anciennes versions, repris par index.MoveLibraries
    name     text NOT NULL,
    dir      text NOT NULL,
    owner_id bigint REFERENCES users ON DELETE CASCADE, -- renseigné = espace personnel
    UNIQUE (kind, dir)
);
CREATE TABLE IF NOT EXISTS members (
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    user_id  bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    role     text NOT NULL CHECK (role IN ('viewer', 'editor', 'manager')),
    PRIMARY KEY (space_id, user_id)
);
CREATE TABLE IF NOT EXISTS trash (
    id            bigserial PRIMARY KEY,
    space_id      bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    original_path text NOT NULL,
    is_dir        boolean NOT NULL,
    size          bigint NOT NULL,
    deleted_at    timestamptz NOT NULL DEFAULT now()
);

-- Un partage vise un chemin ET l'inode trouvé à sa création : si un autre fichier prend ce chemin
-- hors de l'application, le partage se désactive au lieu de l'exposer.
CREATE TABLE IF NOT EXISTS shares (
    id            bigserial PRIMARY KEY,
    space_id      bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path          text NOT NULL,
    is_dir        boolean NOT NULL,
    inode         bigint NOT NULL,
    created_by    bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    target_user   bigint REFERENCES users ON DELETE CASCADE, -- NULL = lien public
    token         text UNIQUE,
    password_hash text,
    expires_at    timestamptz,
    can_write     boolean NOT NULL DEFAULT false,
    trash_id      bigint REFERENCES trash ON DELETE CASCADE, -- élément à la corbeille
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK ((target_user IS NULL) <> (token IS NULL)),
    CHECK (token IS NULL OR NOT can_write)
);

-- Sessions d'édition OnlyOffice : tous ceux qui ouvrent le même fichier partagent la clé.
CREATE TABLE IF NOT EXISTS docs (
    key      text PRIMARY KEY,
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path     text NOT NULL,
    inode    bigint NOT NULL,
    size     bigint NOT NULL,
    mtime    bigint NOT NULL
);

-- Recherche : insensible aux accents, racines françaises.
CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS pg_trgm; -- noms proches, quand rien ne correspond exactement
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_ts_config WHERE cfgname = 'fc_fr') THEN
        CREATE TEXT SEARCH CONFIGURATION fc_fr (COPY = french);
        ALTER TEXT SEARCH CONFIGURATION fc_fr ALTER MAPPING FOR hword, hword_part, word WITH unaccent, french_stem;
    END IF;
END $$;

-- Reflet du disque, reconstruit par le rescan : on peut le vider sans rien perdre.
-- status : pending (à analyser), done, error, skipped (cherchable par son nom seulement).
CREATE TABLE IF NOT EXISTS index_files (
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path     text NOT NULL,
    is_dir   boolean NOT NULL,
    inode    bigint NOT NULL,
    size     bigint NOT NULL,
    mtime    bigint NOT NULL,
    status   text NOT NULL,
    content  text NOT NULL DEFAULT '',
    tsv      tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('fc_fr', translate(regexp_replace(path, '^.*/', ''), '._-', '   ')), 'A') ||
        to_tsvector('fc_fr', content)) STORED,
    PRIMARY KEY (space_id, path)
);
CREATE INDEX IF NOT EXISTS index_files_tsv ON index_files USING gin (tsv);
CREATE INDEX IF NOT EXISTS index_files_pending ON index_files (status) WHERE status = 'pending';

ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled boolean NOT NULL DEFAULT false;

-- Un groupe est une liste de personnes, avec qui on partage.
CREATE TABLE IF NOT EXISTS groups (
    id   bigserial PRIMARY KEY,
    name text NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS group_members (
    group_id bigint NOT NULL REFERENCES groups ON DELETE CASCADE,
    user_id  bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
ALTER TABLE group_members DROP COLUMN IF EXISTS role;

-- Un partage vise une personne, un groupe ou un lien public.
ALTER TABLE shares ADD COLUMN IF NOT EXISTS target_group bigint REFERENCES groups ON DELETE CASCADE;
DO $$
DECLARE c text;
BEGIN
    FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'shares'::regclass AND contype = 'c'
        AND conname <> 'shares_target' AND pg_get_constraintdef(oid) LIKE '%target_user IS NULL%' LOOP
        EXECUTE format('ALTER TABLE shares DROP CONSTRAINT %I', c);
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'shares'::regclass AND conname = 'shares_target') THEN
        ALTER TABLE shares ADD CONSTRAINT shares_target CHECK (num_nonnulls(target_user, target_group, token) = 1);
    END IF;
END $$;

-- Historique de ce qui a été fait dans FlowCloud (pas les changements faits sur le disque).
CREATE TABLE IF NOT EXISTS activity (
    id       bigserial PRIMARY KEY,
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path     text NOT NULL,
    user_id  bigint REFERENCES users ON DELETE SET NULL,
    action   text NOT NULL,
    detail   text NOT NULL DEFAULT '',
    trash_id bigint REFERENCES trash ON DELETE CASCADE,
    at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS activity_path ON activity (space_id, path);

-- Dossiers épinglés dans la barre latérale. path est relatif à l'espace ; share_id indique que
-- l'accès passe par un partage reçu.
CREATE TABLE IF NOT EXISTS pins (
    id       bigserial PRIMARY KEY,
    user_id  bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    share_id bigint REFERENCES shares ON DELETE CASCADE,
    path     text NOT NULL
);

-- Profil. L'e-mail n'est qu'une information : la connexion se fait par nom d'utilisateur.
ALTER TABLE users ADD COLUMN IF NOT EXISTS display_name text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS email text NOT NULL DEFAULT '';
-- avatar : version de la photo de profil (0 = aucune). quota en octets (0 = sans limite).
ALTER TABLE users ADD COLUMN IF NOT EXISTS theme text NOT NULL DEFAULT 'auto';
ALTER TABLE users ADD COLUMN IF NOT EXISTS language text NOT NULL DEFAULT 'fr';
ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar bigint NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS quota bigint NOT NULL DEFAULT 0;

-- L'adresse sert à se connecter : une par compte. Les anciens doublons, purement informatifs
-- jusque-là, sont vidés sauf le premier.
UPDATE users u SET email = '' WHERE email <> ''
    AND EXISTS (SELECT 1 FROM users v WHERE lower(v.email) = lower(u.email) AND v.id < u.id);
CREATE UNIQUE INDEX IF NOT EXISTS users_email ON users (lower(email)) WHERE email <> '';

-- Réglages du traitement en arrière-plan, une seule ligne.
CREATE TABLE IF NOT EXISTS settings (
    one       boolean PRIMARY KEY DEFAULT true CHECK (one),
    content   boolean NOT NULL DEFAULT true
);
INSERT INTO settings DEFAULT VALUES ON CONFLICT DO NOTHING;

ALTER TABLE settings ADD COLUMN IF NOT EXISTS ocr boolean NOT NULL DEFAULT true;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS languages text NOT NULL DEFAULT 'fra+eng';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS documents int NOT NULL DEFAULT 1; -- analysés de front
ALTER TABLE settings ADD COLUMN IF NOT EXISTS update_check boolean NOT NULL DEFAULT true;
-- Modules que l'administrateur active ou non (le contenu des documents : « content »).
ALTER TABLE settings DROP COLUMN IF EXISTS photos, DROP COLUMN IF EXISTS workers, DROP COLUMN IF EXISTS threads,
    DROP COLUMN IF EXISTS transcode;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS office boolean NOT NULL DEFAULT true;
-- Adresse d'OnlyOffice pour le navigateur ; NULL : jamais réglée, celle du fichier .env (anciennes versions) sert.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS office_url text;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS webdav boolean NOT NULL DEFAULT false;
-- Dessins (Excalidraw, dans l'interface) : sans service à installer, activé par défaut.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS draw boolean NOT NULL DEFAULT true;
-- Cloudflare Turnstile à la connexion : la clé secrète ne quitte jamais le serveur.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS turnstile boolean NOT NULL DEFAULT false;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS turnstile_site text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS turnstile_secret text NOT NULL DEFAULT '';
-- IA : un client « compatible OpenAI » (Ollama, Gemini, ChatGPT…). La clé ne quitte jamais le serveur.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai boolean NOT NULL DEFAULT false;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai_provider text NOT NULL DEFAULT 'ollama';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai_url text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai_key text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai_model text NOT NULL DEFAULT '';

-- Contenu précédent d'un fichier remplacé (.flowcloud/versions/<id>). auto : enregistré par un éditeur.
CREATE TABLE IF NOT EXISTS versions (
    id       bigserial PRIMARY KEY,
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path     text NOT NULL,
    size     bigint NOT NULL,
    modified timestamptz NOT NULL,
    user_id  bigint REFERENCES users ON DELETE SET NULL,
    auto     boolean NOT NULL,
    kept_at  timestamptz NOT NULL DEFAULT now(),
    trash_id bigint REFERENCES trash ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS versions_path ON versions (space_id, path);
-- Durées en jours : corbeille (0 = jamais vidée), versions (0 = aucune gardée).
ALTER TABLE settings ADD COLUMN IF NOT EXISTS trash_days int NOT NULL DEFAULT 30;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS trash_since timestamptz NOT NULL DEFAULT now();
ALTER TABLE settings ADD COLUMN IF NOT EXISTS version_days int NOT NULL DEFAULT 30;

-- Ce qu'une personne a ouvert ou modifié récemment (opened_at) et ses favoris (starred).
CREATE TABLE IF NOT EXISTS marks (
    id        bigserial PRIMARY KEY,
    user_id   bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    space_id  bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path      text NOT NULL,
    starred   boolean NOT NULL DEFAULT false,
    opened_at timestamptz,
    trash_id  bigint REFERENCES trash ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS marks_user ON marks (user_id, space_id, path);
-- Empreinte du contenu, calculée seulement pour départager des fichiers de même taille (doublons).
ALTER TABLE index_files ADD COLUMN IF NOT EXISTS hash text NOT NULL DEFAULT '';

-- E-mails (serveur SMTP choisi par l'administrateur). Le mot de passe ne quitte jamais le serveur.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail boolean NOT NULL DEFAULT false;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_host text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_port int NOT NULL DEFAULT 587;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_security text NOT NULL DEFAULT 'starttls'; -- starttls, tls, none
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_user text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_password text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_from text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS site_url text NOT NULL DEFAULT ''; -- pour les liens des e-mails
ALTER TABLE users ADD COLUMN IF NOT EXISTS mail_shares boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mail_changes boolean NOT NULL DEFAULT true;
-- Ce qu'il reste à annoncer à chacun ; vidé à l'envoi.
CREATE TABLE IF NOT EXISTS notifications (
    id       bigserial PRIMARY KEY,
    user_id  bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    space_id bigint NOT NULL REFERENCES spaces ON DELETE CASCADE,
    path     text NOT NULL,
    actor_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    kind     text NOT NULL, -- shared, added, changed
    first_at timestamptz NOT NULL DEFAULT now(),
    last_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notifications_user ON notifications (user_id, space_id, path);

-- Recherche par le sens : chaque passage d'un document a un vecteur, calculé par le service d'IA. vec : un octet
-- signé par dimension ; start : position du passage dans content. embedded : modèle utilisé, vide = à faire.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai_search boolean NOT NULL DEFAULT false;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS ai_embed_model text NOT NULL DEFAULT '';
ALTER TABLE index_files ADD COLUMN IF NOT EXISTS embedded text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS chunks (
    space_id bigint NOT NULL,
    path     text NOT NULL,
    n        int NOT NULL,
    start    int NOT NULL,
    vec      bytea NOT NULL,
    PRIMARY KEY (space_id, path, n),
    FOREIGN KEY (space_id, path) REFERENCES index_files ON DELETE CASCADE ON UPDATE CASCADE
);
