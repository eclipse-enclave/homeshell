import { useId } from 'react';
import { FormField } from './form-field';
import styles from './form-controls.module.css';

export interface SelectOption {
  value: string;
  label: string;
  /** Heading the option is listed under; neighbouring options sharing one form a group. */
  group?: string;
}

/** Options split into runs of neighbours under the same heading (none: ungrouped). */
function groupRuns(options: readonly SelectOption[]) {
  const runs: { group?: string; options: SelectOption[] }[] = [];
  for (const option of options) {
    const last = runs.at(-1);
    if (last && last.group === option.group) last.options.push(option);
    else runs.push({ group: option.group, options: [option] });
  }
  return runs;
}

export interface SelectProps {
  label: string;
  value: string;
  options: readonly SelectOption[];
  onChange: (value: string) => void;
  hint?: string;
  badge?: string;
  /** Validation message shown beneath the control. */
  error?: string;
  disabled?: boolean;
  id?: string;
}

/** Labelled dropdown built on a native `<select>`. */
export function Select({
  label,
  value,
  options,
  onChange,
  hint,
  badge,
  error,
  disabled,
  id,
}: SelectProps) {
  const generatedId = useId();
  const controlId = id ?? generatedId;
  return (
    <FormField label={label} htmlFor={controlId} hint={hint} badge={badge} error={error}>
      <select
        id={controlId}
        className={styles.input}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={disabled}
      >
        {groupRuns(options).map((run) => {
          const items = run.options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ));
          return run.group === undefined ? (
            items
          ) : (
            <optgroup key={`group:${run.group}:${run.options[0].value}`} label={run.group}>
              {items}
            </optgroup>
          );
        })}
      </select>
    </FormField>
  );
}

export default Select;
