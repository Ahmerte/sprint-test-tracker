-- Two active (not archived) projects cannot have the same name, ignoring case.
-- Archived projects are not checked, so an old name can be reused after archiving.
-- Un-archiving a project whose name is now taken fails with a unique violation:
-- handlers answer 409 (see isUniqueViolation). Suggested by Adnan.
CREATE UNIQUE INDEX one_active_project_name ON projects (lower(name)) WHERE NOT archived;
