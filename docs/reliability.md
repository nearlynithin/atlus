# Reliability drills

## Load harness

`cmd/loadtest` creates synthetic users in the range `base .. base+users-1` and calls
`store.CreateAssignmentsForUser` for each one. Run it inside the compose network so it
can reach PostgreSQL:

```bash
CGO_ENABLED=0 go build -o /tmp/atlus-loadtest ./cmd/loadtest

podman run --rm --network deploy_default -v /tmp/atlus-loadtest:/loadtest:ro \
  -e "DATABASE_URL=postgresql://$POSTGRES_USER:$POSTGRES_PASSWORD@postgres:5432/$POSTGRES_DB?sslmode=disable" \
  localhost/atlus:dev /loadtest -users 100 -base -2000000

# remove the synthetic users and every cascaded row afterwards
podman run --rm --network deploy_default -v /tmp/atlus-loadtest:/loadtest:ro \
  -e "DATABASE_URL=postgresql://$POSTGRES_USER:$POSTGRES_PASSWORD@postgres:5432/$POSTGRES_DB?sslmode=disable" \
  localhost/atlus:dev /loadtest -users 100 -base -2000000 -cleanup
```

## 100-user burst

Observed on 2026-11-28 with five published levels:

```text
users=100 assignments=500 outbox=500 elapsed=191ms
```

After the worker drained the queue:

- 100 synthetic users.
- 500 assignments, five per user, all `ready`.
- 500 outbox rows, all `published`.
- Level 1 outbox rows used priority `9`; the other 400 used priority `1`.
- No user had more or fewer than five assignments.
- RabbitMQ queues were empty with one consumer.

Cleanup removed all 100 users and their 500 assignments.
