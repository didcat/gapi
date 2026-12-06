CREATE TABLE api_scopes (
    name text PRIMARY KEY
);

INSERT INTO api_scopes (name) VALUES ('metrics:read');

LOCK TABLE api_keys IN ACCESS EXCLUSIVE MODE;

CREATE TABLE api_key_scopes (
    key_hash bytea REFERENCES api_keys (key_hash) ON DELETE CASCADE,
    scope text REFERENCES api_scopes (name),
    PRIMARY KEY (key_hash, scope)
);

INSERT INTO api_key_scopes (key_hash, scope)
SELECT DISTINCT k.key_hash, s.name
FROM api_keys AS k CROSS JOIN LATERAL unnest(k.scopes) AS s(name);

ALTER TABLE api_keys DROP COLUMN scopes;

CREATE OR REPLACE FUNCTION issue_api_key(purpose text, scopes text[])
RETURNS TABLE (api_key text, fingerprint text)
LANGUAGE plpgsql AS $$
DECLARE
    cats CONSTANT text[] := ARRAY[
        'bartholomeu', 'biscoito', 'bolinha', 'chico', 'cleiton', 'floquinho', 'frajola', 'jasmim', 'mingau', 'pacoca', 'pingo',
        'archie', 'charlie', 'chester', 'jasper', 'milo', 'oliver', 'oscar', 'toby', 'whiskers', 'winston',
        'hana', 'haru', 'kiko', 'mikan', 'momo', 'neko', 'sora', 'tama', 'yuki',
        'alfonso', 'bruno', 'dante', 'enzo', 'fritz', 'gaston', 'hugo', 'leon', 'loki', 'luna', 'nina', 'otto', 'salem', 'simba',
        'augustus', 'bartholomew', 'cornelius', 'edgar', 'ernest', 'francis', 'gilbert', 'humphrey', 'montgomery', 'theodore',
        'garfield', 'tom', 'felix'
    ];
    label text := lower(regexp_replace(purpose, '^\s+|\s+$', '', 'g') COLLATE "C");
    digest bytea;
BEGIN
    IF label IS NULL OR label COLLATE "C" !~ '^[a-z][a-z0-9-]{0,31}$' THEN
        RAISE EXCEPTION 'Invalid API key purpose' USING ERRCODE = '22023';
    END IF;

    IF scopes IS NULL THEN
        RAISE EXCEPTION 'API key scopes must be a list' USING ERRCODE = '22004';
    END IF;

    api_key := format('did:%s:%s:%s',
        cats[1 + floor(random() * cardinality(cats))::int],
        label,
        translate(encode(gen_random_bytes(32), 'base64'), '+/=', '-_')
    );
    digest := sha256(convert_to(api_key, 'UTF8'));

    INSERT INTO api_keys (key_hash) VALUES (digest);
    INSERT INTO api_key_scopes (key_hash, scope)
    SELECT digest, name FROM unnest(scopes) AS requested(name)
    ON CONFLICT DO NOTHING;

    fingerprint := encode(digest, 'hex');
    RETURN NEXT;
END;
$$;
