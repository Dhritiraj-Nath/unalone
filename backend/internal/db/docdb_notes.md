# Amazon DocumentDB Pre-Production Compatibility Checklist

Local development runs **MongoDB 7**. Before deploying Unalone to **Amazon DocumentDB**, verify every item below against the **exact target cluster engine version** (e.g. 5.0 instance-based vs 8.0 / elastic cluster) in a staging VPC cluster.

## 1. Engine Version & Deployment Mode
- [ ] Record exact engine version (`db.version()` / AWS console cluster version) and mode (instance-based vs elastic cluster).
- [ ] Confirm TLS CA bundle (`global-bundle.pem`) and `retryWrites=false` (if required by engine version) in `MONGODB_URI`.

## 2. Partial Unique Indexes (`join_requests`)
Unalone enforces **one active pending request per `(meetup_id, user_id)`** via:
```js
db.join_requests.createIndex(
  { meetup_id: 1, user_id: 1 },
  {
    name: "uniq_join_requests_pending_meetup_user",
    unique: true,
    partialFilterExpression: { status: { $eq: "pending" } }
  }
)
```
DocumentDB constraints to verify:
- [ ] Partial indexes require **DocumentDB 5.0+ instance-based clusters** — confirm support if using elastic clusters or another engine version.
- [ ] `partialFilterExpression` only supports `$eq`, `$exists`, top-level `$and`, and range operators (`$gt`/`$gte`/`$lt`/`$lte`). No array operators.
- [ ] Never combine `partialFilterExpression` with `sparse: true`.
- [ ] Query predicates must match the partial filter expression and exact data type (string `"pending"`).
- [ ] **Functional test:** Insert two `"pending"` requests for the same `(meetup_id, user_id)` → second MUST fail with duplicate key error `11000`. Transition first to `"rejected"` or `"cancelled"` → inserting a new `"pending"` request MUST succeed.

## 3. Multi-Document Transactions (Atomic Join / Accept / Account Deletion Cascade)
DocumentDB constraints (supported in **4.0+**):
- [ ] **No cursors inside transactions** — use single-document queries or bounded non-cursor commands inside transaction callbacks.
- [ ] **No implicit collection creation inside transactions** — `db.EnsureIndexes` pre-creates all 9 collections at startup. Verify all 9 exist before serving traffic.
- [ ] **1-minute non-configurable write lock timeout** — keep transactions short (slot reservation + participant insert + request status update only). Never call Redis, FCM, or external HTTP APIs inside a transaction.
- [ ] **Conditional `$expr` update test** — verify `AtomicCapacityReserveFilter` (`participant_count < max_capacity` AND `status == "active"`) works cleanly inside a transaction and prevents overbooking under concurrent goroutines.
- [ ] **Transient write conflict retry** — wrap transactions with `mongo.Session.WithTransaction` (or explicit retry on `TransientTransactionError`).

## 4. `2dsphere` Geospatial Indexes (`meetups.public_location.point`)
DocumentDB constraints:
- [ ] Only GeoJSON **`Point`** documents are supported (legacy `2d` indexes are **not** supported).
- [ ] Verify coordinate order is strictly **`[longitude, latitude]`**.
- [ ] Test discovery queries (`$nearSphere`, `$geoNear`, `$geoWithin`) with `.explain("executionStats")` and confirm `IXSCAN` on `idx_meetups_public_location_2dsphere`.
- [ ] Do not include `public_location.point` in any compound wildcard index.
- [ ] Confirm public discovery projections explicitly **exclude `exact_venue`**.

## 5. Schema / Index Alignment Checks
- [ ] Verify all 9 collections and indexes exist via `db.<coll>.getIndexes()` after running `EnsureIndexes`:
  `users`, `meetups`, `join_requests`, `meetup_participants`, `messages`, `blocks`, `reports`, `meetup_confirmations`, `device_tokens`.
- [ ] **Reconcile `meetup_confirmations` field name:** `domain.MeetupConfirmation` uses `confirmed_at` (`EnsureIndexes` indexes `(meetup_id, confirmed_at)`). Align `docs/specs/database.md` if needed so specs match code.
- [ ] Confirm Redis is strictly configured as volatile Pub/Sub / cache (no durable chat history depends on Redis).
- [ ] Confirm no personal live location fields exist in any collection schema.

## 6. Fallback Plan (If Target Engine Fails a Check)
- If partial unique indexes are unsupported on the selected engine/mode: enforce single-pending-request uniqueness via a deterministic sentinel key inside a transaction (e.g. an active lock document) or upgrade to a compatible engine version before launch.
- If `MongoDB Atlas` is preferred over DocumentDB to eliminate parity gaps, confirm VPC peering / private link and data residency requirements with security before cutover.
