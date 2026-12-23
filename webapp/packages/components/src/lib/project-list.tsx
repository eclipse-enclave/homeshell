import type { Project } from '@homeshell/model';
import type { KeyboardEvent } from 'react';
import { isModified, type KeyHelp, moveFocus } from './keys';
import { StatusDot } from './status-dot';
import styles from './project-list.module.css';
import { titleWhenTruncated } from './truncated-title';

export interface ProjectListProps {
  projects: readonly Project[];
  selectedId: string | null;
  onSelect: (projectId: string) => void;
}

/** The keys of the project list, described for the user. */
export const PROJECT_LIST_KEYS: readonly KeyHelp[] = [
  {
    keys: ['arrowup', 'arrowdown'],
    label: 'Select the previous or next project',
  },
  { keys: ['home', 'end'], label: 'Select the first or last project' },
];

/**
 * The selectable project list for the sidebar. Each entry shows the
 * project's aggregate state as reported by the daemon.
 *
 * The list is one tab stop (roving tabindex), on the selected project, and
 * the keys of PROJECT_LIST_KEYS select another and move focus to it. Every
 * entry has a tabindex of its own, without which WebKit on macOS leaves a
 * button out of the Tab order and gives it no focus on a click.
 */
export function ProjectList({ projects, selectedId, onSelect }: ProjectListProps) {
  if (projects.length === 0) {
    return <p className={styles.empty}>No projects yet.</p>;
  }
  const tabStopId = projects.some((project) => project.id === selectedId)
    ? selectedId
    : projects[0].id;

  const handleKeyDown = (event: KeyboardEvent<HTMLUListElement>) => {
    if (isModified(event)) return;
    const entries = Array.from(
      event.currentTarget.querySelectorAll<HTMLElement>('button'),
    );
    const next = moveFocus(event, entries);
    if (next !== undefined) onSelect(projects[next].id);
  };

  return (
    <ul className={styles.list} onKeyDown={handleKeyDown}>
      {projects.map((project) => {
        const selected = project.id === selectedId;
        const count = project.workstreams.length;
        return (
          <li key={project.id}>
            <button
              type="button"
              className={styles.item}
              aria-current={selected ? 'true' : undefined}
              tabIndex={project.id === tabStopId ? 0 : -1}
              onClick={() => onSelect(project.id)}
            >
              <StatusDot state={project.effectiveState} />
              <span className={styles.itemBody}>
                <span
                  className={styles.name}
                  {...titleWhenTruncated(project.name)}
                >
                  {project.name}
                </span>
                <span className={styles.meta}>
                  {count === 1 ? '1 workstream' : `${count} workstreams`}
                  {project.gitBacked ? ' · git' : ''}
                </span>
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

export default ProjectList;
