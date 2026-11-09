---
use: directory
title: Directory Structure Conventions
short: 'Get directory structure conventions: cmd/, internal/, pkg/ layout, naming, and file organisation rules'
group: Architecture & Design
---



The specification documents have been processed into AI-friendly content

# Directory Structure Convention

The first step in project development is establishing a reasonable directory structure, which directly impacts project maintainability.

There is no official Go project directory standard in the community. The most widely accepted scheme is [`golang-standards/project-layout`](https://github.com/golang-standards/project-layout) ([Chinese documentation](https://github.com/golang-standards/project-layout/blob/master/README_zh-CN.md)). Many large open-source projects adopt the directory conventions recommended by `project-layout`.

## Directory Design Rules

- All `main` entry-point files must be placed under the `cmd/` directory.

## Directory Naming Rules

- All directory names use lowercase.

- When combining multiple words in a directory name, separate words with hyphens (`-`). Example: `gen-onex-gorm-model`.

- Naming conventions under `cmd/`:
    - Code generation tools: prefixed with `gen-`
    - Applications: prefixed with `<app-abbreviation>-`
    - Static analysis / linting tools: prefixed with `lint-`

- To keep import paths short, directory names should be as brief as possible while remaining readable and understandable.
