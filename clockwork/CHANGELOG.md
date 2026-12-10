# Changelog

## 0.1.0 - 2026-12-09

- First release: records each request's status, duration, headers, queries and log entries, and serves them to the Clockwork browser extension.
- Refuses to start without `CLOCKWORK_AUTHENTICATION` unless `APP_ENV` is `local` or `testing`.
- Never records the log mailer's and log SMS sender's previews, which can hold password reset links.
- Stores headers that carry a URL, such as `Referer`, without their query string.
