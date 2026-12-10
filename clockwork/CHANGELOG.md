# Changelog

## Unreleased

- First release: records each request's status, duration, headers, queries and log entries, and serves them to the Clockwork browser extension.
- Clockwork refuses to start without `CLOCKWORK_AUTHENTICATION` unless `APP_ENV` is `local` or `testing`.
- The log mailer's and log SMS sender's previews, which can hold password reset links, are no longer recorded.
- Headers that carry a URL, such as `Referer`, are stored without their query string.
