-- +goose Up
ALTER TABLE `results_propagate`
  ADD COLUMN `source_id` VARCHAR(255) NULL INVISIBLE
    COMMENT 'Free-form origin of the propagation request; not a foreign key';

ALTER TABLE `results_propagate_internal`
  ADD COLUMN `source_id` VARCHAR(255) NULL INVISIBLE
    COMMENT 'Free-form origin of the propagation request; not a foreign key',
  ADD COLUMN `source_inbox_id` BIGINT NULL INVISIBLE
    COMMENT 'Inbox row id that supplied source_id; used only to pick the latest known source when rows merge';

-- +goose Down
ALTER TABLE `results_propagate_internal`
  DROP COLUMN `source_inbox_id`,
  DROP COLUMN `source_id`;

ALTER TABLE `results_propagate`
  DROP COLUMN `source_id`;
