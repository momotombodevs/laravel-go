# Changelog

## 0.1.0 - 2026-12-09

- First release: receive chunked uploads from Resumable.js, Flow.js, simple-uploader.js, Dropzone, and Content-Range clients, assemble each file once on a storage disk, and clear stale uploads hourly.
- Deletes an upload as soon as its chunks hold more than `CHUNKUPLOAD_MAX_SIZE`, so a client can't store more than that by inventing a chunk total, overlapping its `Content-Range` chunks, or retrying a chunk after a `413`.
- Hands over an assembled file even when deleting its chunks fails, and reports the error, so the client doesn't assemble it a second time.
