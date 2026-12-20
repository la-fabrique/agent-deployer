# Production mode, optimized image: build-time options are applied once here (kc.sh build) instead of being
# recomputed on every start as in development mode (start-dev). Started with kc.sh start --optimized (compose.yml).
FROM quay.io/keycloak/keycloak:26.8.1

# Embedded database (dev-file) and local cache: a single node, nothing survives a container re-creation (the realm is
# re-imported on every start).
ENV KC_DB=dev-file \
    KC_CACHE=local \
    KC_HEALTH_ENABLED=true

RUN /opt/keycloak/bin/kc.sh build
