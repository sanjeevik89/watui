# Contributing to WaTUI

Thank you for your interest in contributing to WaTUI! This document provides guidelines and instructions for contributing.

## Code of Conduct

- Be respectful and inclusive
- Focus on constructive criticism
- Help others learn and grow
- Report issues privately if they involve security

## How to Contribute

### Reporting Bugs

1. Check if the bug has already been reported
2. Include your environment (OS, Go version, terminal)
3. Provide steps to reproduce
4. Include expected vs actual behavior
5. Attach logs or error messages

### Suggesting Features

1. Check if the feature has been requested
2. Describe the use case and benefit
3. Provide examples or mockups if helpful
4. Be open to discussion

### Submitting Code

1. Fork the repository
2. Create a feature branch: `git checkout -b feature/my-feature`
3. Make your changes
4. Add tests for new functionality
5. Run `make test`, and `go test ./...` in `whatsapp-bridge/` if you changed the bridge (see [docs/TESTING.md](docs/TESTING.md))
6. Run `make fmt` to format code
7. Commit with clear messages
8. Push to your fork
9. Create a Pull Request

## Development Setup

```bash
# Clone your fork
git clone https://github.com/YOUR_USERNAME/watui.git
cd watui

# Install dependencies
go mod download

# Build
make build

# Run tests
make test

# Run the application
make run
```

## Code Guidelines

### Go Style

- Follow [Effective Go](https://golang.org/doc/effective_go)
- Run `gofmt` before committing
- Use `go vet` to catch issues
- Keep functions small and focused

### Architecture

- Respect the Elm Architecture pattern
- Never mutate state outside of `Update()`
- Use channels for goroutine communication
- Add comments to exported functions

### Naming

- Use clear, descriptive names
- Avoid abbreviations except for common ones (msg, err, ctx)
- Use camelCase for variables/functions
- Use PascalCase for types/interfaces

### Comments

- Document exported functions and types
- Explain the "why", not just the "what"
- Keep comments concise and clear
- Update comments when code changes

## Testing

[docs/TESTING.md](docs/TESTING.md) describes how WaTUI is tested: the Go tests and their mock
bridge, trying it by hand, scripted terminal runs with `scripts/pty_drive.py`, checks against
real WhatsApp, and release checks.

- Write tests for new features
- Aim for >80% code coverage
- Use table-driven tests for multiple cases
- Mock external dependencies

```go
func TestFeature(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        want    string
        wantErr bool
    }{
        {
            name:  "valid input",
            input: "test",
            want:  "expected",
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // test implementation
        })
    }
}
```

## Commit Messages

- Use imperative mood ("Add feature" not "Added feature")
- Keep subject line under 50 characters
- Add detailed description after blank line
- Reference issues: "Fixes #123"

Example:
```
Add contact search functionality

Implement search bar in contact sidebar with fuzzy matching.
Users can now quickly find contacts by name.

Fixes #42
```

## Pull Request Process

1. Update documentation if needed
2. Add yourself to contributors (if applicable)
3. Ensure CI/CD passes
4. Respond to review comments
5. Keep PR focused on one feature/fix

## Documentation

- Update README.md for user-facing changes
- Update docs/ for significant changes
- Add comments to complex code
- Update CHANGELOG.md
- Add examples for new features

## Areas Where Help is Needed

- 🎨 UI/UX improvements
- 🧪 Testing (unit and integration)
- 📚 Documentation and examples
- 🐛 Bug fixes and stability
- ⚡ Performance optimization
- 🌍 Internationalization (i18n)

## Questions?

- Open a discussion on GitHub
- Check existing documentation
- Review similar code in the project

## Recognition

Contributors are recognized in:
- GitHub contributors page
- CONTRIBUTORS.md file
- Release notes

Thank you for helping make WaTUI better! 🙏
