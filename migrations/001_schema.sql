-- Shared schema for Sprint Test Tracker. Owned by Mert.
-- Do not edit an applied migration; add a new numbered file instead (002_...sql).
-- Derived statuses (test passed/failed, requirement verified/failed/waiting)
-- are NOT stored: they are computed from step_results on every read.

CREATE TABLE projects (
  id          BIGSERIAL PRIMARY KEY,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  archived    BOOLEAN NOT NULL DEFAULT FALSE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE epics (
  id          BIGSERIAL PRIMARY KEY,
  project_id  BIGINT NOT NULL REFERENCES projects(id),
  title       TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  priority    TEXT NOT NULL DEFAULT 'medium' CHECK (priority IN ('high','medium','low')),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE requirements (
  id          BIGSERIAL PRIMARY KEY,
  epic_id     BIGINT NOT NULL REFERENCES epics(id),
  title       TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  priority    TEXT NOT NULL DEFAULT 'medium' CHECK (priority IN ('high','medium','low')),
  status      TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','approved','deprecated')),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE acceptance_criteria (
  id             BIGSERIAL PRIMARY KEY,
  requirement_id BIGINT NOT NULL REFERENCES requirements(id) ON DELETE CASCADE,
  position       INT NOT NULL,
  text           TEXT NOT NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE test_cases (
  id             BIGSERIAL PRIMARY KEY,
  requirement_id BIGINT NOT NULL REFERENCES requirements(id),
  title          TEXT NOT NULL,
  description    TEXT NOT NULL DEFAULT '',
  preconditions  TEXT NOT NULL DEFAULT '',
  copied_from_id BIGINT REFERENCES test_cases(id) ON DELETE SET NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE test_steps (
  id              BIGSERIAL PRIMARY KEY,
  test_case_id    BIGINT NOT NULL REFERENCES test_cases(id) ON DELETE CASCADE,
  position        INT NOT NULL CHECK (position >= 1),
  action          TEXT NOT NULL,
  expected_result TEXT NOT NULL,
  CONSTRAINT test_steps_order UNIQUE (test_case_id, position) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE sprints (
  id          BIGSERIAL PRIMARY KEY,
  project_id  BIGINT NOT NULL REFERENCES projects(id),
  name        TEXT NOT NULL,
  start_date  DATE NOT NULL,
  end_date    DATE NOT NULL,
  status      TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned','active','completed')),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (end_date >= start_date)
);
-- Bir projede aynı anda en fazla bir aktif sprint olabilir.
CREATE UNIQUE INDEX one_active_sprint_per_project ON sprints(project_id) WHERE status = 'active';

CREATE TABLE sprint_requirements (
  sprint_id      BIGINT NOT NULL REFERENCES sprints(id) ON DELETE CASCADE,
  requirement_id BIGINT NOT NULL REFERENCES requirements(id),
  added_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (sprint_id, requirement_id)
);

CREATE TABLE test_runs (
  id           BIGSERIAL PRIMARY KEY,
  test_case_id BIGINT NOT NULL REFERENCES test_cases(id),
  sprint_id    BIGINT REFERENCES sprints(id),
  executed_by  TEXT NOT NULL DEFAULT '',
  started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at  TIMESTAMPTZ
);

-- Adımın o anki metni de kopyalanır: adım sonradan düzenlense veya silinse de geçmiş bozulmaz.
CREATE TABLE step_results (
  id            BIGSERIAL PRIMARY KEY,
  test_run_id   BIGINT NOT NULL REFERENCES test_runs(id) ON DELETE CASCADE,
  test_step_id  BIGINT REFERENCES test_steps(id) ON DELETE SET NULL,
  step_position INT NOT NULL,
  step_action   TEXT NOT NULL,
  step_expected TEXT NOT NULL,
  status        TEXT NOT NULL CHECK (status IN ('pass','fail')),
  note          TEXT NOT NULL DEFAULT '',
  recorded_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (test_run_id, test_step_id)
);

-- Indexes on foreign keys used by list pages and status queries.
CREATE INDEX epics_project_idx        ON epics(project_id);
CREATE INDEX requirements_epic_idx    ON requirements(epic_id);
CREATE INDEX criteria_requirement_idx ON acceptance_criteria(requirement_id);
CREATE INDEX test_cases_req_idx       ON test_cases(requirement_id);
CREATE INDEX sprints_project_idx      ON sprints(project_id);
CREATE INDEX sprint_reqs_req_idx      ON sprint_requirements(requirement_id);
CREATE INDEX test_runs_case_idx       ON test_runs(test_case_id, started_at DESC, id DESC);
CREATE INDEX test_runs_sprint_idx     ON test_runs(sprint_id);
CREATE INDEX step_results_run_idx     ON step_results(test_run_id);
