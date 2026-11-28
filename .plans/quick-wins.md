# 🎯 Quick Wins - Immediate Action Items

## 📋 Overview

This document contains the immediate, high-impact, low-risk refactoring tasks that can be completed quickly to improve code quality. These are the "quick wins" from the master plan.

**Total Estimated Time**: 2-3 hours  
**Priority**: High  
**Risk**: Minimal to None  
**Impact**: Immediate code quality improvement

---

## 🚀 Task List

### Task 1: Remove Technical Debt Markers
**Estimate**: 30 minutes | **Priority**: High | **Risk**: None

#### 1.1 Remove FIXME in config.go
- **File**: `internal/config/config.go:405`
- **Current Code**:
  ```go
  // FIXME at some point clearly show old vs new value instead just 'changed'
  func (c *Config) Diff(next *Config) Diff {
  ```
- **Action**: 
  - Either implement the improvement (show old vs new values) OR
  - Remove the comment if the current behavior is acceptable
- **Decision Needed**: Keep current behavior or enhance Diff function
- **Files to Modify**: `internal/config/config.go`

#### 1.2 Remove FIXME in stream_guard.go
- **File**: `internal/provider/stream_guard.go:9`
- **Current Code**:
  ```go
  // FIXME: might have be increased... maybe also expose to config?
  const streamIdleTimeout = 300 * time.Second
  ```
- **Action**:
  - Either expose timeout to config OR
  - Remove comment if 300s is the final decision
- **Decision Needed**: Make configurable or accept current value
- **Files to Modify**: `internal/provider/stream_guard.go`

#### 1.3 Remove FIXME in ui.go
- **File**: `internal/ui/ui.go:39`
- **Current Code**:
  ```go
  //FIXME potentially encapsulate the whole UI handling in a separate thing that then has the color scheme inside... but ok for now
  type Scheme struct {
  ```
- **Action**:
  - Either implement UI encapsulation OR
  - Remove comment if current structure is acceptable
- **Decision Needed**: Keep current UI structure or refactor
- **Files to Modify**: `internal/ui/ui.go`

**Checklist**:
- [ ] Address or remove FIXME in config.go
- [ ] Address or remove FIXME in stream_guard.go  
- [ ] Address or remove FIXME in ui.go

---

### Task 2: Inline Single-Use Function
**Estimate**: 15 minutes | **Priority**: Medium | **Risk**: None

#### 2.1 Inline languageFromFile
- **File**: `internal/config/config.go:172-196`
- **Current Code**:
  ```go
  func DetectLanguage(projectRoot string) string {
      // Check for common language indicators
      files := []string{...}
      for _, file := range files {
          path := filepath.Join(projectRoot, file)
          if _, err := os.Stat(path); err == nil {
              return languageFromFile(file)  // <-- Only call site
          }
      }
      return ""
  }
  
  func languageFromFile(filename string) string {
      switch filename {
          case "pom.xml": return "java-maven"
          // ... 10+ cases
      }
      return ""
  }
  ```
- **Action**: Move switch statement into `DetectLanguage` function
- **Benefit**: Reduces function count, eliminates unnecessary indirection
- **Files to Modify**: `internal/config/config.go`

**Checklist**:
- [ ] Inline languageFromFile into DetectLanguage
- [ ] Remove languageFromFile function
- [ ] Verify all tests still pass

---

### Task 3: Simplify Pipeline Loading
**Estimate**: 20 minutes | **Priority**: Medium | **Risk**: None

#### 3.1 Remove Alternative Naming Logic
- **File**: `internal/cli/run.go:400-406`
- **Current Code**:
  ```go
  // If the file doesn't exist, try without hyphens (e.g., java-maven -> javamaven)
  if _, err := os.Stat(pipelinePath); os.IsNotExist(err) {
      // Try alternative naming: replace hyphens with underscores
      altLanguage := strings.ReplaceAll(language, "-", "_")
      altPath := filepath.Join(pipelineDir, altLanguage+".toml")
      if _, err := os.Stat(altPath); err == nil {
          pipelinePath = altPath
      }
  }
  ```
- **Action**: Remove this fallback logic
- **Reason**: 
  - Adds complexity for minimal benefit
  - Users can name files consistently
  - Standard convention is hyphenated names (java-maven.toml)
- **Files to Modify**: `internal/cli/run.go`

**Checklist**:
- [ ] Remove alternative naming fallback logic
- [ ] Simplify loadLanguagePipeline function
- [ ] Update any documentation mentioning naming conventions

---

### Task 4: Fix Pipeline Source Message
**Estimate**: 15 minutes | **Priority**: Medium | **Risk**: None

#### 4.1 Clean Up Confirmation Message
- **File**: `internal/cli/run.go` (confirmPipeline function calls)
- **Current Issue**: Pipeline source message may show redundant path information
- **Action**: Ensure clean, non-redundant messaging in pipeline confirmation
- **Files to Modify**: `internal/cli/run.go`

**Checklist**:
- [ ] Review confirmPipeline function and its call sites
- [ ] Ensure clean, user-friendly messages
- [ ] Test pipeline approval flow

---

## 📋 Implementation Order

### Recommended Sequence

1. **Task 1: Remove Technical Debt Markers** (30 min)
   - Quick, no functional changes
   - Cleans up code immediately

2. **Task 2: Inline Single-Use Function** (15 min)
   - Simple refactoring
   - No behavior change

3. **Task 3: Simplify Pipeline Loading** (20 min)
   - Removes unnecessary complexity
   - Slight behavior change (only hyphenated names)

4. **Task 4: Fix Pipeline Source Message** (15 min)
   - Improves user experience
   - Polish

---

## 🎯 Verification Checklist

### After Each Task
- [ ] Code compiles without errors
- [ ] All existing tests pass
- [ ] No breaking changes to functionality
- [ ] Code formatting is correct (`go fmt`)

### After All Tasks
- [ ] Full test suite passes
- [ ] Build succeeds
- [ ] Vet passes (`go vet`)
- [ ] Lint passes (if configured)

---

## 📊 Impact Summary

| Task | Lines Removed | Complexity Reduced | Readability Improved |
|------|---------------|-------------------|---------------------|
| 1.1-1.3 | 3 comments | Minimal | ✅ Yes |
| 2.1 | ~25 lines | ✅ Yes | ✅ Yes |
| 3.1 | ~8 lines | ✅ Yes | ✅ Yes |
| 4.1 | ~2-3 lines | Minimal | ✅ Yes |

**Total Impact**: ~40 lines removed, significant complexity reduction, improved readability

---

## 🔧 Implementation Notes

### Task 1: Decision Guide for FIXME Comments

For each FIXME comment, decide:

1. **Is this a real issue that should be fixed now?**
   - If yes: Implement the fix
   - If no: Remove the comment

2. **Is this a future enhancement?**
   - If yes: Create a GitHub issue and remove the comment
   - If no: Remove the comment

### Task 2: Inlining Functions

When inlining `languageFromFile`:
- Keep the switch statement logic intact
- Ensure all test cases still pass
- Consider adding a comment explaining the mapping

### Task 3: Removing Alternative Naming

When removing the hyphen/underscore fallback:
- Document the naming convention (hyphenated names)
- Ensure existing pipeline files use correct naming
- Consider adding validation for pipeline filenames

---

## 📝 Related Files

- `internal/config/config.go` - Main config file
- `internal/cli/run.go` - CLI orchestration
- `internal/provider/stream_guard.go` - Stream timeout handling
- `internal/ui/ui.go` - UI components

---

## 🔗 References

- [Master Refactoring Plan](./refactoring-master-plan.md) - Overall refactoring strategy
- [Technical Debt Tracker](./tech-debt.md) - Detailed debt items

---

*Status: Ready for Implementation*
*Priority: High*
*Estimated Completion: 2-3 hours*