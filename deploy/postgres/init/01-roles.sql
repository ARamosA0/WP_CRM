-- Solo para desarrollo local (docker compose). Corre una vez, al crear el
-- volumen de datos, como el superusuario POSTGRES_USER.
--
-- app_user es el rol sin LOGIN que recibe los permisos sobre las tablas (lo
-- crea también la migración 00001 si falta). app_login es el usuario con el
-- que se conecta la app: no es superusuario ni tiene BYPASSRLS, así que RLS
-- siempre aplica.
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_user') THEN
    CREATE ROLE app_user NOLOGIN NOSUPERUSER NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_login') THEN
    CREATE ROLE app_login LOGIN PASSWORD 'app_login' NOSUPERUSER NOBYPASSRLS;
  END IF;
END $$;
GRANT app_user TO app_login;
