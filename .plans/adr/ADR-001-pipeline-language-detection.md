# ADR-001: Automatic Pipeline Language Detection

## 📅 Date
2025-01-XX

## ✅ Status
✅ Accepted

## 👤 Author
Koko

## 🎯 Context

When working on projects in different languages, users need to define verification pipelines that are appropriate for each language (e.g., `mvn test` for Java, `go test` for Go). Previously, pipelines could only be defined at the project level (`.koko/pipeline.toml`).

This meant that:
1. Users had to create the same pipeline file for every project of the same language
2. New projects required manual pipeline setup before verification could work
3. There was no way to provide sensible defaults for common language ecosystems

We wanted to enable language-specific default pipelines that would be automatically used when a project doesn't have its own pipeline definition.

## 💡 Decision

We decided to implement **automatic language detection with convention-based pipeline discovery**:

1. **Language Detection**: Automatically detect the project language by checking for common language-specific files (e.g., `pom.xml` for Java Maven, `go.mod` for Go)

2. **Pipeline Discovery**: Look for pipeline files in `~/.koko/pipelines/` directory that match the detected language name (e.g., `java-maven.toml`, `go.toml`)

3. **Fallback Chain**:
   - First, try project-specific pipeline (`.koko/pipeline.toml`)
   - If not found, detect language and look for matching pipeline in `~/.koko/pipelines/`
   - If neither found, no verification pipeline is used

4. **Naming Convention**: Use hyphenated language identifiers (e.g., `java-maven`, `java-gradle`, `nodejs`, `python`, `rust`, `go`, `ruby`, `php`, `c-cpp`, `csharp`)

## 🔄 Alternatives Considered

### Alternative 1: Configuration-Based Language Mapping
```toml
[pipelines.languages]
java-maven = "path/to/java-maven.toml"
go = "path/to/go.toml"
```
**Pros**:
- Explicit mapping in configuration
- Flexible path configuration
- Easy to understand

**Cons**:
- Requires configuration changes for each language
- More complex setup
- Configuration file grows with each language
- Users need to know the language identifiers

**Why Rejected**: Adds unnecessary configuration complexity. Convention over configuration is simpler for this use case.

### Alternative 2: Built-in Pipeline Definitions
```go
var builtinPipelines = map[string]string{
    "go":       "go test ./...",
    "java":     "mvn test",
    // ...
}
```
**Pros**:
- No file management needed
- Works out of the box
- Easy to maintain

**Cons**:
- Hardcoded pipelines can't be customized
- Requires code changes to add new languages
- Less flexible for different frameworks (e.g., Maven vs Gradle for Java)
- Can't handle project-specific variations

**Why Rejected**: Too inflexible. Users need the ability to customize pipelines for their specific needs.

### Alternative 3: Plugin System
```go
type PipelinePlugin interface {
    Detect(root string) bool
    GetPipeline() Pipeline
}
```
**Pros**:
- Very extensible
- Third parties can add support for new languages
- Clean separation of concerns

**Cons**:
- Significant complexity
- Overkill for current needs
- Harder to maintain
- Security implications (loading external plugins)

**Why Rejected**: Too complex for current requirements. Can be considered in the future if the need arises.

### Alternative 4: Environment Variable Based
```bash
export KOKO_JAVA_PIPELINE=/path/to/java.toml
export KOKO_GO_PIPELINE=/path/to/go.toml
```
**Pros**:
- No configuration files needed
- Easy to override per-session

**Cons**:
- Hard to manage many languages
- Not discoverable
- Doesn't work well with multiple projects
- Environment variable pollution

**Why Rejected**: Not scalable and not user-friendly for multiple languages.

## ⚖️ Consequences

### Positive Consequences

1. **Improved Developer Experience**: New projects of known languages work immediately with appropriate pipelines
2. **Reduced Boilerplate**: No need to copy pipeline files to every project
3. **Easy Customization**: Users can still override with project-specific pipelines
4. **Discoverability**: Users can see available pipelines in `~/.koko/pipelines/`
5. **Extensibility**: Easy to add support for new languages by adding a file

### Negative Consequences

1. **Convention Requirement**: Users must follow the naming convention (hyphenated language identifiers)
2. **Detection Limitations**: Language detection is based on file presence, which might not work for all project structures
3. **Priority**: Project-specific pipelines always take precedence, which is correct but might be unexpected
4. **Error Messages**: Need to clearly indicate when a language-specific pipeline is being used vs project-specific

### Neutral Consequences

1. **New Directory**: Requires `~/.koko/pipelines/` directory to exist (created automatically when needed)
2. **File System Dependencies**: Relies on file system operations for detection

## 📝 Implementation Details

### Language Detection Algorithm
```go
func DetectLanguage(projectRoot string) string {
    files := []string{
        "pom.xml",           // Java Maven
        "build.gradle",      // Java Gradle / Kotlin / Groovy
        "package.json",      // Node.js
        "requirements.txt",  // Python
        "pyproject.toml",    // Python
        "Cargo.toml",        // Rust
        "go.mod",           // Go
        "Gemfile",          // Ruby
        "composer.json",    // PHP
        "Makefile",         // C/C++
        ".csproj",          // C#
    }
    
    for _, file := range files {
        path := filepath.Join(projectRoot, file)
        if _, err := os.Stat(path); err == nil {
            return languageFromFile(file)
        }
    }
    return ""
}
```

### Pipeline Loading Logic
```go
func loadVerifier(projectRoot, kokoRoot string, cfg *config.Config) pushpuppet.Verifier {
    // 1. Try project-specific pipeline
    pipeline, err := verify.Load(projectPipelinePath)
    
    if err != nil && os.IsNotExist(err) {
        // 2. Try language-specific default
        pipeline, err = loadLanguagePipeline(projectRoot, cfg, kokoRoot)
    }
    
    // 3. If still no pipeline, return nil (no verification)
    if err != nil {
        return nil
    }
    
    // 4. Handle trust/approval
    // ...
}
```

### Pipeline Discovery
```go
func loadLanguagePipeline(projectRoot, kokoRoot string) (verify.Pipeline, error) {
    language := config.DetectLanguage(projectRoot)
    if language == "" {
        return verify.Pipeline{}, os.ErrNotExist
    }
    
    pipelinePath := filepath.Join(kokoRoot, "pipelines", language+".toml")
    return verify.Load(pipelinePath)
}
```

## 🎯 Future Considerations

1. **Detection Improvements**: Add more sophisticated language detection (e.g., checking file contents, directory structure)
2. **Framework Detection**: Extend to detect specific frameworks (e.g., Spring Boot, Django, Rails)
3. **Pipeline Inheritance**: Allow pipelines to extend/inherit from other pipelines
4. **Pipeline Versioning**: Support multiple versions of pipelines for the same language
5. **Remote Pipelines**: Allow loading pipelines from remote repositories

## 📊 Success Metrics

- [x] Language detection works for all supported languages
- [x] Pipeline discovery finds correctly named files
- [x] Project-specific pipelines take precedence
- [x] Trust/approval system works with language pipelines
- [x] Clear user feedback about which pipeline is being used

## 🔗 Related
- [Master Refactoring Plan](../refactoring-master-plan.md)
- [Quick Wins](../quick-wins.md)
- [Technical Debt Tracker](../tech-debt.md)

---

*Created: 2025-01-XX*
*Last Updated: 2025-01-XX*