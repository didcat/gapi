INSERT INTO api_scopes (name) VALUES ('auth:register'), ('auth:verify')
ON CONFLICT (name) DO NOTHING;
