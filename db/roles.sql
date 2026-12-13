\getenv api_password BID_API_DB_PASSWORD
SELECT 'CREATE ROLE bid_gateway LOGIN'
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'bid_gateway')
\gexec
ALTER ROLE bid_gateway PASSWORD :'api_password';
GRANT CONNECT ON DATABASE bid_room TO bid_gateway;
GRANT USAGE ON SCHEMA public TO bid_gateway;
GRANT SELECT, UPDATE (id) ON tender TO bid_gateway;
GRANT SELECT, INSERT ON sealed_bid, audit_event TO bid_gateway;
