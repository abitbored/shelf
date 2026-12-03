# Reviews and deletion

Use an operator database session to review reports. List pending reports with `SELECT review_id, reason FROM review_reports WHERE status = 'open'`. Keep reports and review text out of public logs.

To hide a review and resolve its reports, bind its UUID to the same parameter in these statements inside one transaction:

```sql
UPDATE reviews SET moderation = 'hidden', revision = revision + 1 WHERE id = $1;
UPDATE review_reports SET status = 'resolved' WHERE review_id = $1;
```

The next request for the permalink, title summary, or spoiler body uses the public visibility view. The author can see the moderation state. Only an operator can restore visibility.

Account deletion requires explicit confirmation and identity-provider authentication within five minutes. Configure the provider to return the OIDC auth_time claim and honor prompt=login. Removing the user cascades to their sessions, library entries, reviews, and reports. Local Docker volumes have no automatic backups; manually created backups expire under their operator's retention policy. For hosted backups, apply the retention setting documented in the Terraform configuration and expire manual snapshots separately. Restore into an isolated database and reconcile deletions before returning it to service.
