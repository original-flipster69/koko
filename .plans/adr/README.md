# 📋 Architecture Decision Records (ADRs)

## 📚 About ADRs

Architecture Decision Records (ADRs) capture important architectural decisions made during the development of Koko. Each ADR documents:

- **The context** - What problem are we trying to solve?
- **The decision** - What did we decide to do?
- **The alternatives** - What other options did we consider?
- **The consequences** - What are the implications of this decision?

ADRs are **not** for tracking every small decision, but rather the significant architectural choices that have long-term impact on the codebase.

---

## 📋 ADR Template

```markdown
# ADR-00X: [Short Title]

## 📅 Date
YYYY-MM-DD

## ✅ Status
- ✅ Accepted
- ❌ Rejected
- 🔄 Proposed
- 🏜️ Deprecated
- 🗑️ Superseded by ADR-00Y

## 👤 Author
@username

## 🎯 Context
[Describe the problem or opportunity we're addressing. What forces are at play?]

## 💡 Decision
[Describe the decision we made. What are we going to do?]

## 🔄 Alternatives Considered
[List the alternatives we considered. Why didn't we choose them?]

## ⚖️ Consequences
[Describe the consequences of this decision. What are the trade-offs? What becomes easier? What becomes harder?]

## 📝 Notes
[Any additional notes, references, or context.]

## 🔗 Related
- [ADR-00Y: Related Decision]
- [Issue #123]
- [Documentation]
```

---

## 📚 Existing ADRs

| ADR | Title | Status | Date |
|-----|-------|--------|------|
| [ADR-001](./adr/ADR-001-pipeline-language-detection.md) | Pipeline Language Detection | ✅ Accepted | TBD |

---

## 🎯 How to Use ADRs

### Creating a New ADR

1. **Check for existing ADRs** - Make sure this decision hasn't already been documented
2. **Use the template** - Copy the template above and fill it in
3. **Get feedback** - Discuss with the team before finalizing
4. **Save as ADR-XXX** - Use the next available number
5. **Update this index** - Add your ADR to the table above

### Updating an ADR

- ADRs are **immutable** - Once accepted, they should not be changed
- If a decision is reversed, create a new ADR that supersedes the old one
- Use the "Superseded by" status to indicate replacement

### ADR Lifecycle

```
Proposed → Accepted → (Deprecated/Superseded)
   ↓
Rejected
```

---

## 📊 ADR Statistics

- **Total ADRs**: 1
- **Accepted**: 1
- **Proposed**: 0
- **Rejected**: 0
- **Deprecated**: 0
- **Superseded**: 0

---

## 🔗 References

- [ADR GitHub Repository](https://github.com/joel-costigliola/adr-tools)
- [ADR Template by M. Fowler](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions)
- [ADR Best Practices](https://adr.github.io/)

---

*Last Updated: Initial Version*