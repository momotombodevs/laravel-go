# Changelog

## 0.1.0 - 2026-12-09

- First release: a `cssinliner` mailer that inlines the CSS of each email, from its `<style>` elements, its linked stylesheets in `public`, and the files in `CSSINLINER_FILES`, before another mailer delivers it.
- The `cssinliner` mailer refuses to start when `CSSINLINER_MAILER` is a failover mailer that tries `cssinliner`, and returns an error instead of looping when the mailer it hands email to sends the email back.
