import { fireEvent, render, screen } from '@testing-library/react';

import { Select } from './select';

const options = [
  { value: 'a', label: 'Alpha' },
  { value: 'b', label: 'Beta' },
];

describe('Select', () => {
  it('renders the label, options and current value', () => {
    render(
      <Select label="Letter" value="b" options={options} onChange={vi.fn()} />
    );
    const control = screen.getByLabelText('Letter') as HTMLSelectElement;
    expect(control.value).toBe('b');
    expect(screen.getByRole('option', { name: 'Alpha' })).toBeTruthy();
  });

  it('reports the chosen value', () => {
    const onChange = vi.fn();
    render(
      <Select label="Letter" value="a" options={options} onChange={onChange} />
    );
    fireEvent.change(screen.getByLabelText('Letter'), { target: { value: 'b' } });
    expect(onChange).toHaveBeenCalledWith('b');
  });

  it('lists grouped options under headings that cannot be picked', () => {
    const { container } = render(
      <Select
        label="Agent"
        value=""
        options={[
          { value: '', label: 'Automatic' },
          { value: 'enclave/claude', label: 'Claude', group: 'Eclipse Enclave' },
          { value: 'enclave/theia', label: 'Theia IDE', group: 'Eclipse Enclave' },
          { value: 'local/codex', label: 'Codex', group: 'Local System' },
        ]}
        onChange={vi.fn()}
      />
    );
    const groups = Array.from(container.querySelectorAll('optgroup'));
    expect(groups.map((g) => g.label)).toEqual(['Eclipse Enclave', 'Local System']);
    expect(Array.from(groups[0].querySelectorAll('option')).map((o) => o.value)).toEqual([
      'enclave/claude',
      'enclave/theia',
    ]);
    // Automatic stays outside any group, and the headings are not options.
    expect(container.querySelector('select > option')?.textContent).toBe('Automatic');
    expect(screen.getAllByRole('option')).toHaveLength(4);
  });

  it('renders a badge and can be disabled', () => {
    render(
      <Select
        label="Letter"
        value="a"
        options={options}
        onChange={vi.fn()}
        badge="applies when supported"
        disabled
      />
    );
    expect(screen.getByText('applies when supported')).toBeTruthy();
    expect((screen.getByLabelText('Letter') as HTMLSelectElement).disabled).toBe(true);
  });
});
