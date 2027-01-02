-- Report platform chosen at task creation (bug bounty): the default submission
-- format for this task's findings export (hackerone/bugcrowd/intigriti), so the
-- report comes out already shaped for the right platform. Empty = generic.
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS report_platform TEXT NOT NULL DEFAULT '';
