# 🎯 Koko Refactoring Master Plan

## 📋 Overview

This document outlines the comprehensive refactoring plan for the Koko codebase. The goal is to improve code quality, maintainability, and architecture while maintaining backward compatibility.

---

## 🎯 Objectives

1. **Eliminate Technical Debt** - Remove obsolete code, FIXME comments, and unused functionality
2. **Improve Architecture** - Better separation of concerns and package organization
3. **Enhance Code Quality** - Standardize patterns, improve error handling, and logging
4. **Boost Performance** - Optimize file operations and caching
5. **Strengthen Security** - Add additional safety validations

---

## 📊 Current State Assessment

### Codebase Statistics
- **Total Files**: ~60 Go files
- **Lines of Code**: ~15,000+ 
- **Test Coverage**: Good in most areas, missing in some packages
- **Package Count**: 18 internal packages

### Key Strengths
- ✅ Clean package separation in most areas
- ✅ Good test coverage for core functionality
- ✅ Consistent use of Go idioms
- ✅ Well-structured configuration system

### Key Weaknesses
- ❌ Technical debt markers (FIXME/TODO comments)
- ❌ Some packages have grown too large
- ❌ Inconsistent error handling patterns
- ❌ Mixed logging approaches
- ❌ Pipeline system logic is scattered

---

## 🚀 Phase 1: Cleanup & Quick Wins (Week 1)

### Work Items

#### 1.1 Remove Technical Debt Markers
- **File**: `internal/config/config.go:405`
- **Task**: Address or remove FIXME comment about Diff function
- **Action**: Either implement the improvement or remove the comment
- **Priority**: High
- **Estimate**: 30 minutes

#### 1.2 Remove Technical Debt Markers
- **File**: `internal/provider/stream_guard.go:9`
- **Task**: Address or remove FIXME about stream idle timeout
- **Action**: Either expose to config or remove comment
- **Priority**: High
- **Estimate**: 30 minutes

#### 1.3 Remove Technical Debt Markers
- **File**: `internal/ui/ui.go:39`
- **Task**: Address or remove FIXME about UI encapsulation
- **Action**: Either implement encapsulation or remove comment
- **Priority**: High
- **Estimate**: 1 hour

#### 1.4 Inline Single-Use Functions
- **File**: `internal/config/config.go:172-196`
- **Task**: Inline `languageFromFile` function into `DetectLanguage`
- **Reason**: Function is only called once, adds unnecessary indirection
- **Priority**: Medium
- **Estimate**: 15 minutes

#### 1.5 Simplify Pipeline Loading
- **File**: `internal/cli/run.go:400-406`
- **Task**: Remove alternative naming logic (hyphen vs underscore)
- **Reason**: Unnecessary complexity, users can name files consistently
- **Priority**: Medium
- **Estimate**: 20 minutes

#### 1.6 Standardize Error Handling in Verify Package
- **Files**: `internal/verify/*.go`
- **Task**: Ensure consistent use of `%w` for error wrapping
- **Priority**: Medium
- **Estimate**: 1 hour

#### 1.7 Add Missing Unit Tests
- **Files**: `internal/ignore/ignore.go`, `internal/project/project.go`
- **Task**: Add comprehensive unit tests
- **Priority**: Medium
- **Estimate**: 2-3 hours

### Phase 1 Deliverables
- [ ] All FIXME/TODO comments addressed or removed
- [ ] Single-use functions inlined
- [ ] Unnecessary complexity removed
- [ ] Consistent error handling in verify package
- [ ] Missing unit tests added

---

## 🏗️ Phase 2: Architectural Improvements (Week 2-3)

### Work Items

#### 2.1 Consolidate Pipeline System
- **New Package**: `internal/pipeline/`
- **Current Locations**: 
  - `internal/config/config.go` (language detection)
  - `internal/cli/run.go` (pipeline loading)
  - `internal/verify/*` (pipeline parsing, execution, trust)
- **Tasks**:
  1. Create `internal/pipeline/detector.go` - Move language detection
  2. Create `internal/pipeline/loader.go` - Consolidate pipeline loading logic
  3. Create `internal/pipeline/trust.go` - Move trust store (from verify/)
  4. Update imports across codebase
- **Priority**: High
- **Estimate**: 4-6 hours
- **Benefits**: Single responsibility, better testability, clearer separation

#### 2.2 Split Large Files

##### 2.2.1 Split pushpuppet.go (34.5K lines)
- **New Files**:
  - `internal/pushpuppet/agent.go` - Core agent logic
  - `internal/pushpuppet/editing.go` - File editing operations  
  - `internal/pushpuppet/verification.go` - Verification integration
  - `internal/pushpuppet/session.go` - Already exists, keep
  - `internal/pushpuppet/tools.go` - Already exists, keep
  - `internal/pushpuppet/history.go` - Already exists, keep
- **Priority**: High
- **Estimate**: 3-4 hours

##### 2.2.2 Split editor.go (13.5K lines)
- **New Files**:
  - `internal/editor/editor.go` - Core editing logic
  - `internal/editor/undo.go` - Undo stack and operations
  - `internal/editor/guards.go` - File modification guards
- **Priority**: Medium
- **Estimate**: 2-3 hours

##### 2.2.3 Split run.go (13.2K lines)
- **New Files**:
  - `internal/cli/run.go` - Main orchestration
  - `internal/cli/setup.go` - Initialization and setup
  - `internal/cli/pipeline.go` - Pipeline-related CLI logic
- **Priority**: Medium
- **Estimate**: 2-3 hours

#### 2.3 Standardize Logging
- **Files**: All packages
- **Task**: Replace direct `fmt.Print*` calls with `slog`
- **Specific Locations**:
  - `internal/cli/run.go:127` - User prompts
  - `internal/ui/spinner.go:53,68` - Spinner output
  - `internal/verify/runner.go:83-84` - Result formatting
- **Priority**: Medium
- **Estimate**: 2-3 hours
- **Note**: Separate UI output from logging

#### 2.4 Improve Configuration System
- **File**: `internal/config/config.go`
- **Task**: Move language detection to separate package
- **New Package**: `internal/detect/` or add to `internal/project/`
- **Priority**: Medium
- **Estimate**: 1-2 hours

### Phase 2 Deliverables
- [ ] Consolidated pipeline system in `internal/pipeline/`
- [ ] Split large files into manageable chunks
- [ ] Consistent logging using `slog`
- [ ] Cleaner configuration system

---

## 🔧 Phase 3: Code Quality Enhancements (Week 4)

### Work Items

#### 3.1 Error Handling Standardization
- **Files**: All packages
- **Tasks**:
  - Ensure all errors use `%w` for wrapping
  - Add context to error messages
  - Create error types for common error categories
- **Priority**: Medium
- **Estimate**: 3-4 hours

#### 3.2 Interface Abstractions

##### 3.2.1 Sandbox Interface
- **File**: `internal/sandbox/sandbox.go`
- **Task**: Create interface for sandbox operations
- **Benefits**: Enable mock implementations for testing
```go
type Sandbox interface {
    ValidatePath(path string) error
    ReadFile(path string) ([]byte, error)
    WriteFile(path string, data []byte) error
    ListDir(path string) ([]os.DirEntry, error)
}
```
- **Priority**: Medium
- **Estimate**: 2 hours

##### 3.2.2 Provider Interface Enhancement
- **Files**: `internal/provider/*.go`
- **Task**: Add abstraction for common provider operations
- **Priority**: Low
- **Estimate**: 2-3 hours

#### 3.3 Performance Optimizations

##### 3.3.1 Pipeline Caching
- **Files**: `internal/pipeline/*` (after consolidation)
- **Task**: Add cache for parsed pipeline definitions
- **Implementation**: Hash-based caching with invalidation
- **Priority**: Medium
- **Estimate**: 2 hours

##### 3.3.2 Batch File Detection
- **File**: `internal/pipeline/detector.go` (after move)
- **Task**: Replace sequential `os.Stat` calls with `os.ReadDir`
- **Priority**: Low
- **Estimate**: 1 hour

##### 3.3.3 Streaming File Operations
- **Files**: Various file reading operations
- **Task**: Add streaming support for large files
- **Priority**: Low
- **Estimate**: 2-3 hours

### Phase 3 Deliverables
- [ ] Consistent error handling patterns
- [ ] Interface abstractions for key components
- [ ] Performance optimizations implemented

---

## 🔒 Phase 4: Security Tightening (Week 5)

### Work Items

#### 4.1 Pipeline Command Validation
- **Files**: `internal/pipeline/*`
- **Task**: Add validation for pipeline commands
- **Implementation**: Similar to existing command policy
- **Priority**: High
- **Estimate**: 2 hours

#### 4.2 Enhanced Sandbox Security
- **Files**: `internal/sandbox/*`
- **Tasks**:
  - Add explicit allow lists for sensitive operations
  - Enhance path validation
  - Add operation logging
- **Priority**: High
- **Estimate**: 3-4 hours

#### 4.3 Trust Store Improvements
- **File**: `internal/pipeline/trust.go` (after move)
- **Tasks**:
  - Add path canonicalization to prevent traversal
  - Add trust store validation
  - Add expiration for approvals
- **Priority**: Medium
- **Estimate**: 2 hours

#### 4.4 Secret Scanning Enhancement
- **Files**: `internal/privacy/*`
- **Task**: Enhance PII and secret detection patterns
- **Priority**: Medium
- **Estimate**: 2-3 hours

### Phase 4 Deliverables
- [ ] Pipeline command validation
- [ ] Enhanced sandbox security
- [ ] Improved trust store
- [ ] Better secret scanning

---

## 📚 Phase 5: Documentation & Polish (Ongoing)

### Work Items

#### 5.1 Documentation Updates
- **Files**: All documentation files
- **Tasks**:
  - Update architecture documentation
  - Add package-level documentation
  - Update examples to reflect changes
- **Priority**: Medium
- **Estimate**: 4-6 hours

#### 5.2 Code Review & Cleanup
- **Files**: All modified files
- **Tasks**:
  - Final code review pass
  - Remove any remaining dead code
  - Ensure consistent style
- **Priority**: Medium
- **Estimate**: 2-3 hours

#### 5.3 Performance Profiling
- **Files**: All packages
- **Tasks**:
  - Run performance profiling
  - Identify and address bottlenecks
  - Document performance characteristics
- **Priority**: Low
- **Estimate**: 2-3 hours

---

## 📊 Implementation Priority Matrix

| Phase | Priority | Effort | Impact | Dependencies |
|-------|----------|--------|--------|--------------|
| 1.1-1.3 | High | Low | Medium | None |
| 1.4-1.5 | Medium | Low | Medium | None |
| 1.6 | Medium | Medium | Medium | None |
| 1.7 | Medium | Medium | High | None |
| 2.1 | High | High | High | Phase 1 |
| 2.2 | High | High | High | Phase 1 |
| 2.3 | Medium | Medium | Medium | Phase 1 |
| 2.4 | Medium | Medium | Medium | Phase 1 |
| 3.1 | Medium | Medium | Medium | Phase 2 |
| 3.2 | Medium | Medium | High | Phase 2 |
| 3.3 | Medium | Medium | Medium | Phase 2 |
| 4.1-4.4 | High | Medium | High | Phase 3 |
| 5.1-5.3 | Medium | Medium | Medium | All phases |

---

## 🎯 Quick Wins (Can Start Immediately)

### Immediate Actions (Estimate: 2-3 hours total)

1. **Remove FIXME/TODO Comments** (30 min)
   - `internal/config/config.go:405`
   - `internal/provider/stream_guard.go:9`
   - `internal/ui/ui.go:39`

2. **Inline languageFromFile** (15 min)
   - `internal/config/config.go:172-196`

3. **Remove Alternative Naming Logic** (20 min)
   - `internal/cli/run.go:400-406`

4. **Fix Pipeline Source Message** (15 min)
   - Clean up duplicate path display in confirmation

### Total Quick Wins: ~2.5 hours, High Impact, Zero Risk

---

## 📈 Success Metrics

### Code Quality Metrics
- [ ] **Cyclomatic Complexity**: Reduce average complexity per function
- [ ] **Lines per File**: No file > 1000 lines (currently 34.5K max)
- [ ] **Test Coverage**: Maintain or improve current coverage
- [ ] **Technical Debt**: Zero FIXME/TODO comments in code

### Performance Metrics
- [ ] **Pipeline Loading**: < 100ms for cached pipelines
- [ ] **Language Detection**: < 50ms per project
- [ ] **Memory Usage**: No regression in memory footprint

### Maintainability Metrics
- [ ] **Package Count**: Better organized, logical grouping
- [ ] **File Count**: Increased (due to splitting), but more manageable
- [ ] **Code Review Time**: Reduced due to smaller, focused changes

---

## ⚠️ Constraints & Considerations

### Must Maintain
- ✅ **Backward Compatibility**: No breaking changes to existing functionality
- ✅ **Test Coverage**: All existing tests must continue to pass
- ✅ **API Stability**: Public interfaces remain unchanged
- ✅ **User Experience**: No degradation in user experience

### Risk Mitigation
- **Incremental Changes**: Make small, reviewable changes
- **Feature Flags**: Consider feature flags for major changes
- **Rollback Plan**: Ensure ability to revert changes if issues arise
- **Testing**: Comprehensive testing at each phase

### Dependencies
- Phase 2 depends on Phase 1 completion
- Phase 3 depends on Phase 2 completion
- Phase 4 can start after Phase 2
- Phase 5 is ongoing throughout

---

## 📅 Timeline Estimate

| Phase | Duration | Start Date | End Date |
|-------|----------|------------|----------|
| Phase 1 | 1 week | TBD | TBD |
| Phase 2 | 2 weeks | After Phase 1 | After Phase 1 + 2 weeks |
| Phase 3 | 1 week | After Phase 2 | After Phase 2 + 1 week |
| Phase 4 | 1 week | After Phase 3 | After Phase 3 + 1 week |
| Phase 5 | Ongoing | Start | End + 1 week |

**Total Estimated Duration**: 5-6 weeks (part-time)

---

## 👥 Roles & Responsibilities

- **Architect**: Define package structure and interfaces
- **Developer**: Implement refactoring changes
- **Reviewer**: Ensure code quality and consistency
- **Tester**: Verify functionality and performance

---

## 📝 Change Log

| Date | Change | Author |
|------|--------|--------|
| TBD | Initial plan created | Koko |

---

## 🔗 Related Documents

- [Architecture Decision Records](./plans/adr/) - ADRs for major architectural decisions
- [Technical Debt Tracker](./plans/tech-debt.md) - Detailed technical debt items
- [Testing Strategy](./plans/testing.md) - Testing approach for refactored code

---

*Last Updated: Initial Version*
*Status: Draft*
*Next Review: After Phase 1 completion*