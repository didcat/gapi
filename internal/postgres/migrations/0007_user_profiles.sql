ALTER TABLE registration_requests
    ADD COLUMN locale text NOT NULL DEFAULT 'en' CHECK (locale IN ('en', 'pt', 'ca'));

ALTER TABLE users
    ADD COLUMN username text COLLATE "C" CHECK (username ~ '^[A-Za-z0-9]{3,32}$'),
    ADD COLUMN display_name text CHECK (char_length(display_name) BETWEEN 1 AND 64),
    ADD COLUMN bio text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 500);

CREATE UNIQUE INDEX users_username_ci_key ON users (lower(username));

CREATE FUNCTION generate_username(locale text) RETURNS text
LANGUAGE plpgsql VOLATILE AS $$
DECLARE
    cats CONSTANT text[] := ARRAY[
        'bartholomeu', 'biscoito', 'bolinha', 'chico', 'cleiton', 'floquinho', 'frajola', 'jasmim', 'mingau', 'pacoca', 'pingo',
        'archie', 'charlie', 'chester', 'jasper', 'milo', 'oliver', 'oscar', 'toby', 'whiskers', 'winston',
        'hana', 'haru', 'kiko', 'mikan', 'momo', 'neko', 'sora', 'tama', 'yuki',
        'alfonso', 'bruno', 'dante', 'enzo', 'fritz', 'gaston', 'hugo', 'leon', 'loki', 'luna', 'nina', 'otto', 'salem', 'simba',
        'augustus', 'bartholomew', 'cornelius', 'edgar', 'ernest', 'francis', 'gilbert', 'humphrey', 'montgomery', 'theodore',
        'garfield', 'tom', 'felix'
    ];
    adjectives CONSTANT text[] := CASE locale
        WHEN 'pt' THEN ARRAY['bravo', 'esperto', 'feliz', 'quieto']
        WHEN 'ca' THEN ARRAY['valent', 'eixerit', 'content', 'tranquil']
        ELSE ARRAY['brave', 'clever', 'happy', 'quiet']
    END;
    alphabet CONSTANT text := 'abcdefghijklmnopqrstuvwxyz0123456789';
    candidate text;
BEGIN
    LOOP
        candidate := adjectives[1 + floor(random() * cardinality(adjectives))::int]
            || cats[1 + floor(random() * cardinality(cats))::int];

        FOR i IN 1..6 LOOP
            candidate := candidate || substr(alphabet, 1 + floor(random() * 36)::int, 1);
        END LOOP;

        IF NOT EXISTS (SELECT 1 FROM users WHERE lower(username) = candidate) THEN
            RETURN candidate;
        END IF;
    END LOOP;
END;
$$;

DO $$
DECLARE
    account_id bigint;
    candidate text;
BEGIN
    FOR account_id IN SELECT id FROM users LOOP
        candidate := generate_username('en');
        UPDATE users SET username = candidate, display_name = candidate WHERE id = account_id;
    END LOOP;
END;
$$;

ALTER TABLE users
    ALTER COLUMN username SET NOT NULL,
    ALTER COLUMN username SET DEFAULT generate_username('en'),
    ALTER COLUMN display_name SET NOT NULL;

CREATE FUNCTION default_display_name() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.display_name := NEW.username;

    RETURN NEW;
END;
$$;

CREATE TRIGGER users_default_display_name
    BEFORE INSERT ON users FOR EACH ROW WHEN (NEW.display_name IS NULL)
    EXECUTE FUNCTION default_display_name();
