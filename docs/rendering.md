# Rendering

## Purpose

Rendering covers `TemplateRenderer`'s placeholder substitution, what it refuses, the split between the text and
HTML bodies, and the absence of any locale fallback.

## Requirements

### Requirement: Placeholders are `{{name}}`, substituted single-pass
Placeholders SHALL be `{{name}}`, exactly. Substitution SHALL be single-pass, so a value containing `{{other}}` is
never re-scanned.

#### Scenario: A substituted value containing a placeholder-like string is not re-scanned
- **WHEN** a variable's value itself contains `{{other}}`
- **THEN** it is inserted literally into the rendered text and never re-scanned as a placeholder

### Requirement: A placeholder with no variable throws; an unused variable is ignored
A placeholder with no matching variable SHALL raise `TemplateRenderingException`. Variables no template uses SHALL
be ignored, silently — one map often serves several templates.

#### Scenario: A placeholder with no matching variable throws
- **WHEN** a template contains a placeholder for which no variable was supplied
- **THEN** rendering raises `TemplateRenderingException`

#### Scenario: An unused variable is ignored
- **WHEN** a variable is supplied that no placeholder in the template references
- **THEN** rendering succeeds and the unused variable is silently ignored

### Requirement: A line break introduced by a substituted value is refused, same as the author's own
A line break introduced into the subject BY a value SHALL be refused after substitution, exactly as the template
author's own line break in the subject was refused before it.

#### Scenario: A substituted value introduces a line break into the subject
- **WHEN** a variable's value contains a line break and is substituted into the subject
- **THEN** rendering is refused after substitution

### Requirement: Both bodies take the same variables; only the HTML body escapes
Both the text and HTML bodies SHALL take the same variables. Every value substituted into the HTML body SHALL be
escaped — `&` first, then `<`, `>`, `"` and `'` as `&#39;` — and the text body's values SHALL NOT be escaped. The
template author writes the markup; a variable is data.

#### Scenario: HTML body escapes a substituted value in order
- **WHEN** a value is substituted into the HTML body
- **THEN** it is escaped in this order: `&` first, then `<`, `>`, `"` and `'` (as `&#39;`)

#### Scenario: Text body values are not escaped
- **WHEN** the same value is substituted into the text body
- **THEN** it is inserted unescaped

### Requirement: No locale fallback; TemplateRenderer.requiredVariables pins the agreement
There SHALL be no locale fallback: `TemplateCatalog.resolve` returning empty SHALL raise a
`TemplateNotFoundException`, never a guess and never a substitute language. `TemplateRenderer.requiredVariables`
SHALL report what a template needs, so a consumer can pin the agreement with its call site in a test.

#### Scenario: resolve returns empty
- **WHEN** `TemplateCatalog.resolve` returns an empty `Optional` for a requested template id and locale
- **THEN** a `TemplateNotFoundException` is raised
- **AND** no other locale's message is substituted instead

#### Scenario: requiredVariables reports what a template needs
- **WHEN** `TemplateRenderer.requiredVariables` is called for a template
- **THEN** it reports the variables that template needs, so a consumer's test can pin its call site to that set

### Requirement: Values arrive formatted; the library ships no formatting helpers
Dates, money and numbers SHALL be substituted as strings the consumer has already formatted. The library SHALL ship
no formatting helper and SHALL NOT grow one.

#### Scenario: A formatted value is substituted as given
- **WHEN** a consumer passes a date, an amount or a number as a variable
- **THEN** the library applies no formatting of its own to it
- **AND** the library exports no helper for a consumer to format a date, an amount or a number
