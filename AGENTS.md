# AGENTS.md

## Project

This cloud-native Go service ingests the Enron Email Dataset and exposes
aggregated metrics over HTTP.

## Engineering principles

- Prefer simple, idiomatic Go and the standard library where appropriate.
- Introduce dependencies only when they provide clear value.
- Avoid premature abstractions and optimization.
- Keep responsibilities and ownership explicit.
- Handle errors explicitly and provide meaningful context.
- Consider resource usage, concurrency safety and graceful shutdown.

## Development workflow

- Discuss architectural decisions and trade-offs before implementation.
- Work in small, independently reviewable increments.
- Point to the functions, types and tests that embody each design decision.
- Explain unfamiliar concepts and non-obvious implementation details.
- Review each increment with the developer before proceeding to the next.
- Avoid unrelated changes.
- Do not commit, push or merge without explicit instruction.

## Testing

- Write deterministic tests alongside the implementation.
- Cover meaningful failure scenarios and edge cases.
- Avoid external network dependencies in automated tests.
- Use synthetic email data in test fixtures.
- Run formatting, static analysis and relevant tests before completion.

## Documentation

- Document significant design decisions and their trade-offs.
- Keep the README consistent with application behaviour.
- Use English for code, comments and documentation.
