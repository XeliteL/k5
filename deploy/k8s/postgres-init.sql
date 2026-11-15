CREATE USER auth    WITH PASSWORD 'auth';
CREATE USER catalog WITH PASSWORD 'catalog';
CREATE USER media   WITH PASSWORD 'media';

CREATE DATABASE auth_db    OWNER auth;
CREATE DATABASE catalog_db OWNER catalog;
CREATE DATABASE media_db   OWNER media;

REVOKE CONNECT ON DATABASE auth_db, catalog_db, media_db FROM PUBLIC;
