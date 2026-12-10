# Changelog

## 0.1.0 - 2026-12-09

- First release: immutable HTML elements and request-bound forms with CSRF, method spoofing, old input, model binding, and error marking.
- Attribute values are checked as html/template checks them: unsafe URLs render `#ZgotmplZ`, event handlers need `template.JS`, `style` needs `template.CSS`, and `srcdoc` needs `template.HTML`.
