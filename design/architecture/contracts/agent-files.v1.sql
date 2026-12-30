-- Contract, version 1: the agents' files, as the agent deployer and the evaluator read them in the factory's database.
--
-- The factory serves them as views over private tables. This script creates them as tables, for the tests of the
-- readers. The factory's tests check that its views keep the columns and the types below.
--
-- What the factory guarantees
--   * One row per file. path is relative to the agent's folder, with / as separator, without an empty, . or .. segment;
--     no path is both a file and a folder. A segment takes 255 bytes at most, a path 1024.
--     content holds the exact bytes. Modes, links and empty folders are not kept.
--   * executable is true when content starts with the two bytes "#!", and only then: the file is a program the agent
--     may run. It adds nothing to the digests, which cover content.
--   * The definition is the file <agent>.yaml.
--   * A published version is complete and committed before the deployer is asked to run it, and never changes. It is
--     removed only with its agent. need.md is not in it.
--   * A draft holds every file of the workspace, need.md included, and changes at any time.
--   * No row means that the agent or the version does not exist.
--
-- What a reader does
--   * It reads all the files in one SELECT, naming the columns, and ignores a column it does not know.
--   * It checks the digest before it uses the files, and each path before it writes it.
--   * It creates a file whose executable is true with the right to run it, and no other file with it.
--
-- Digests, in lowercase hexadecimal, without the "sha256:" prefix of the agent deployer's API
--   * Published version: SHA-256 over all its files, sorted by the UTF-8 bytes of path; for each one, path, a zero
--     byte, the size in bytes as decimal text, a zero byte, then content.
--   * Draft: SHA-256 of the definition alone.
--   Example, each content ending with one newline:
--     .agents/skills/leave/SKILL.md   Leave rules
--     AGENTS.md                       Réponds en français.
--     support-rh.yaml                 agents: {}
--   published version: 7f600b245ae718e4965e4d1627a57f8354d4e27dc4b4169fc0edfd317389f7a5
--   draft:             81499a7fe1c9e6cf76d123db44f387469ab643f8cbfbd28bb2ca44f2acb976ca
--
-- Access: one login role per reader, created by whoever installs the platform. The factory grants each its view only,
-- and takes it back from any other role when it starts.
--
-- Changing it: a new view or a new column stays in version 1. Anything else (a column renamed, removed or given another
-- type or meaning, another digest) is a new schema, agent_files_v2, with its own contract file, served beside this one
-- until every reader has moved.

CREATE SCHEMA agent_files_v1;

-- Read by the agent deployer: package.reference and package.digest of the deployment name the version.
CREATE TABLE agent_files_v1.published_version_files (
    agent      text    NOT NULL,
    digest     text    NOT NULL,
    path       text    NOT NULL,
    content    bytea   NOT NULL,
    executable boolean NOT NULL,
    PRIMARY KEY (agent, digest, path)
);

-- Read by the evaluator.
CREATE TABLE agent_files_v1.draft_files (
    agent      text    NOT NULL,
    path       text    NOT NULL,
    content    bytea   NOT NULL,
    executable boolean NOT NULL,
    PRIMARY KEY (agent, path)
);
