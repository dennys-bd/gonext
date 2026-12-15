-- Runs once, when the mysqldata volume is first created (see the initdb
-- mount in docker/mysql/compose.yml). `make test` migrates and runs the
-- backend suite against this database, never against `app`.
CREATE DATABASE app_test;
GRANT ALL PRIVILEGES ON app_test.* TO 'app'@'%';
