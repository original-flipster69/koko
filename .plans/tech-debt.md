# 🏗️ Technical Debt Tracker

## 📋 Overview

This document tracks all identified technical debt items in the Koko codebase. Each item includes a description, location, impact assessment, and resolution plan.

**Last Updated**: Initial Assessment  
**Total Items**: 8 identified  
**Critical**: 0 | **High**: 3 | **Medium**: 4 | **Low**: 1

---

## 🚨 Critical Priority (None)

No critical technical debt items identified.

---

## ⚠️ High Priority

### TD-001: FIXME Comment in Config Diff Function
- **Location**: `internal/config/config.go:405`
- **Description**: Comment indicates Diff function should show old vs new values
- **Current Code**:
  ```go
  // FIXME at some point clearly show old vs new value instead just 'changed'
  func (c *Config) Diff(next *Config) Diff {
  ```
- **Impact**: 
  - Diff function only indicates "changed" without showing what changed
  - Makes debugging configuration changes harder
- **Resolution Options**:
  1. **Implement**: Modify Diff function to include old and new values
  2. **Defer**: Create issue and remove comment
  3. **Reject**: Remove comment, accept current behavior
- **Estimate**: 1-2 hours (implement) | 5 minutes (remove)
- **Priority**: High
- **Status**: ⏳ Backlog
- **Related**: Quick Win Task 1.1

### TD-002: FIXME Comment in Stream Guard Timeout
- **Location**: `internal/provider/stream_guard.go:9`
- **Description**: Comment questions if timeout should be configurable
- **Current Code**:
  ```go
  // FIXME: might have be increased... maybe also expose to config?
  const streamIdleTimeout = 300 * time.Second
  ```
- **Impact**:
  - Hardcoded timeout may not be optimal for all use cases
  - No way to adjust without code changes
- **Resolution Options**:
  1. **Implement**: Add timeout to config with sensible default
  2. **Defer**: Create issue and remove comment
  3. **Reject**: Remove comment, accept 300s as final
- **Estimate**: 1 hour (implement) | 5 minutes (remove)
- **Priority**: High
- **Status**: ⏳ Backlog
- **Related**: Quick Win Task 1.2

### TD-003: FIXME Comment in UI Encapsulation
- **Location**: `internal/ui/ui.go:39`
- **Description**: Comment suggests encapsulating UI handling
- **Current Code**:
  ```go
  //FIXME potentially encapsulate the whole UI handling in a separate thing that then has the color scheme inside... but ok for now
  type Scheme struct {
  ```
- **Impact**:
  - UI handling is currently spread across multiple files
  - Color scheme management could be more encapsulated
- **Resolution Options**:
  1. **Implement**: Refactor UI package for better encapsulation
  2. **Defer**: Create issue and remove comment
  3. **Reject**: Remove comment, accept current structure
- **Estimate**: 2-3 hours (implement) | 5 minutes (remove)
- **Priority**: High
- **Status**: ⏳ Backlog
- **Related**: Quick Win Task 1.3

---

## 📊 Medium Priority

### TD-004: Unnecessary Function Indirection (languageFromFile)
- **Location**: `internal/config/config.go:172-196`
- **Description**: `languageFromFile` function is only called once
- **Current Code**:
  ```go
  func DetectLanguage(projectRoot string) string {
      // ...
      return languageFromFile(file)
  }
  
  func languageFromFile(filename string) string {
      switch filename { ... }
  }
  ```
- **Impact**:
  - Unnecessary function call overhead
  - Adds cognitive load when reading code
  - Makes code harder to follow
- **Resolution**: Inline function into caller
- **Estimate**: 15 minutes
- **Priority**: Medium
- **Status**: ⏳ Backlog
- **Related**: Quick Win Task 2.1

### TD-005: Unnecessary Complexity in Pipeline Loading
- **Location**: `internal/cli/run.go:400-406`
- **Description**: Alternative naming fallback (hyphen vs underscore) adds complexity
- **Current Code**:
  ```go
  if _, err := os.Stat(pipelinePath); os.IsNotExist(err) {
      altLanguage := strings.ReplaceAll(language, "-", "_")
      altPath := filepath.Join(pipelineDir, altLanguage+".toml")
      if _, err := os.Stat(altPath); err == nil {
          pipelinePath = altPath
      }
  }
  ```
- **Impact**:
  - Adds complexity for minimal benefit
  - Users must understand naming conventions
  - Makes code harder to maintain
- **Resolution**: Remove alternative naming logic, standardize on hyphenated names
- **Estimate**: 20 minutes
- **Priority**: Medium
- **Status**: ⏳ Backlog
- **Related**: Quick Win Task 3.1

### TD-006: Inconsistent Error Handling in Verify Package
- **Location**: `internal/verify/*.go`
- **Description**: Mixed use of error wrapping patterns
- **Current Issues**:
  - Some errors use `%w`, others don't
  - Some errors lack context
  - Inconsistent error message format
- **Impact**:
  - Harder to debug errors
  - Inconsistent error handling patterns
  - Reduced error context
- **Resolution**: Standardize error handling to use `%w` consistently
- **Estimate**: 1 hour
- **Priority**: Medium
- **Status**: ⏳ Backlog
- **Related**: Quick Win Task 1.6

### TD-007: Mixed Logging Approaches
- **Location**: Multiple files
- **Description**: Mix of `fmt.Print*`, `slog`, and direct stdout/stderr writes
- **Current Issues**:
  - `internal/cli/run.go:127` - User prompts use fmt.Printf
  - `internal/ui/spinner.go:53,68` - Spinner uses fmt.Print
  - `internal/verify/runner.go:83-84` - Result formatting uses fmt.Fprintf
- **Impact**:
  - Harder to control output
  - Inconsistent logging levels
  - Difficult to separate logs from UI output
- **Resolution**: Standardize on slog for logging, separate UI output
- **Estimate**: 2-3 hours
- **Priority**: Medium
- **Status**: ⏳ Backlog
- **Related**: Phase 2 Task 2.3

---

## 📝 Low Priority

### TD-008: Large File Size (pushpuppet.go)
- **Location**: `internal/pushpuppet/pushpuppet.go`
- **Description**: File is 34.5K lines, difficult to navigate
- **Impact**:
  - Harder to maintain
  - Difficult to find specific functionality
  - Longer load times (minor)
- **Resolution**: Split into multiple files by functionality
- **Estimate**: 3-4 hours
- **Priority**: Low
- **Status**: ⏳ Backlog
- **Related**: Phase 2 Task 2.2.1

---

## 📊 Summary by Category

### By Priority
| Priority | Count | Total Estimate |
|----------|-------|----------------|
| High | 3 | 2-4 hours |
| Medium | 4 | 5-7 hours |
| Low | 1 | 3-4 hours |

### By Type
| Type | Count | Total Estimate |
|------|-------|----------------|
| FIXME Comments | 3 | 1-3 hours |
| Code Simplification | 2 | 35 minutes |
| Error Handling | 1 | 1 hour |
| Logging | 1 | 2-3 hours |
| File Organization | 1 | 3-4 hours |

### By Package
| Package | Count | Issues |
|---------|-------|--------|
| internal/config | 2 | TD-001, TD-004 |
| internal/provider | 1 | TD-002 |
| internal/ui | 1 | TD-003 |
| internal/cli | 1 | TD-005 |
| internal/verify | 1 | TD-006 |
| internal/cli, internal/ui, internal/verify | 1 | TD-007 |
| internal/pushpuppet | 1 | TD-008 |

---

## 🎯 Resolution Timeline

### Week 1: Quick Wins
- **TD-004**: Inline languageFromFile (15 min)
- **TD-005**: Remove alternative naming logic (20 min)
- **TD-001, TD-002, TD-003**: Address FIXME comments (30 min)

### Week 2: Error Handling & Logging
- **TD-006**: Standardize error handling in verify (1 hour)
- **TD-007**: Standardize logging (2-3 hours)

### Week 3+: Architecture
- **TD-008**: Split large files (3-4 hours)

---

## 🔧 Tracking Status

### Status Definitions
- ⏳ **Backlog**: Identified, not started
- 🔄 **In Progress**: Actively being worked on
- ✅ **Completed**: Resolved and verified
- ❌ **Wont Fix**: Decided not to address
- 🏜️ **Deferred**: Postponed to future

### Current Status
- TD-001: ⏳ Backlog
- TD-002: ⏳ Backlog
- TD-003: ⏳ Backlog
- TD-004: ⏳ Backlog
- TD-005: ⏳ Backlog
- TD-006: ⏳ Backlog
- TD-007: ⏳ Backlog
- TD-008: ⏳ Backlog

---

## 📝 Change Log

| Date | Change | Author |
|------|--------|--------|
| TBD | Initial technical debt assessment | Koko |

---

## 🔗 Related Documents

- [Master Refactoring Plan](./refactoring-master-plan.md) - Overall refactoring strategy
- [Quick Wins](./quick-wins.md) - Immediate action items

---

*Next Review: After Quick Wins completion*
*Status: Active*