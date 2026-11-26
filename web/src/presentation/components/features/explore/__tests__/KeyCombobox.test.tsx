import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import { rankExploreKeys } from '@/presentation/pages/triggers/exploreData';
import i18n from '@/shared/i18n';
import { KeyCombobox } from '../KeyCombobox';

const keys = rankExploreKeys({
  fields: {
    plan: 'string',
    paid: 'boolean',
    cost: 'number',
    _user_agent: 'string',
    ts: 'number',
  },
  stats: {
    plan: { present: 90, distinct: 4 },
    paid: { present: 40, distinct: 1 },
    cost: { present: 50, distinct: 1000, distinctCapped: true },
    _user_agent: { present: 100, distinct: 12 },
  },
  totalEvents: 100,
});

const keyLabel = (key: string): string =>
  (
    ({
      hour: 'Hour of day',
      weekday: 'Weekday',
      '@country': 'Country',
    }) as Record<string, string>
  )[key] ?? key;

interface HarnessProps {
  value?: string | null;
  disabled?: Record<string, string>;
  noneLabel?: string;
  onChange?: (key: string | null) => void;
  withKeys?: typeof keys;
  sampleSize?: number;
}

const Harness: React.FC<HarnessProps> = ({
  value = 'hour',
  disabled,
  noneLabel,
  onChange = () => {},
  withKeys = keys,
  sampleSize,
}) => (
  <I18nextProvider i18n={i18n}>
    {/* eslint-disable-next-line i18next/no-literal-string */}
    <button type="button">before</button>
    <KeyCombobox
      keys={withKeys}
      value={value}
      onChange={onChange}
      label="Show"
      keyLabel={keyLabel}
      disabled={disabled}
      noneLabel={noneLabel}
      sampleSize={sampleSize}
    />
    {/* eslint-disable-next-line i18next/no-literal-string */}
    <button type="button">after</button>
  </I18nextProvider>
);

const trigger = () => screen.getByRole('button', { name: /^Show:/ });
const openList = () => fireEvent.click(trigger());
const optionLabels = () =>
  screen.queryAllByRole('option').map((option) => {
    const labelId = option.getAttribute('aria-labelledby') as string;
    return document.getElementById(labelId)?.textContent;
  });
const search = (text: string) =>
  fireEvent.change(screen.getByRole('combobox'), { target: { value: text } });
const press = (key: string) => fireEvent.keyDown(screen.getByRole('combobox'), { key });
const activeLabel = () => {
  const id = screen.getByRole('combobox').getAttribute('aria-activedescendant') as string;
  return document.getElementById(`${id}-name`)?.textContent;
};

afterEach(async () => {
  await act(async () => {
    await i18n.changeLanguage('en');
  });
});

describe('KeyCombobox', () => {
  it('is closed by default and shows the selected key on the trigger', () => {
    render(<Harness value="plan" />);

    expect(trigger()).toHaveAttribute('aria-label', 'Show: plan');
    expect(trigger()).toHaveAttribute('aria-expanded', 'false');
    expect(trigger()).toHaveAttribute('aria-haspopup', 'listbox');
    expect(screen.queryByRole('listbox')).toBeNull();
  });

  it('opens a combobox wired to a listbox of options, and focuses the search', () => {
    render(<Harness />);
    openList();

    const input = screen.getByRole('combobox');
    const listbox = screen.getByRole('listbox', { name: 'Show' });
    expect(trigger()).toHaveAttribute('aria-expanded', 'true');
    expect(input).toHaveFocus();
    expect(input).toHaveAttribute('aria-controls', listbox.id);
    expect(input).toHaveAttribute('aria-activedescendant');
    expect(screen.getByRole('option', { name: 'Hour of day' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(screen.getByRole('option', { name: 'plan' })).toHaveAttribute('aria-selected', 'false');
  });

  it('groups the keys: Time, Attributes, Numbers, with Technical keys folded', () => {
    render(<Harness />);
    openList();

    const groups = screen.getAllByRole('group').map((group) => group.textContent);
    expect(groups).toHaveLength(3);
    expect(screen.getByRole('group', { name: 'Time' })).toHaveTextContent('Hour of day');
    expect(screen.getByRole('group', { name: 'Attributes' })).toHaveTextContent('values · coverage');
    expect(screen.getByRole('group', { name: 'Numbers' })).toHaveTextContent(
      'each value becomes its own bar',
    );
    expect(optionLabels()).toEqual([
      'Hour of day',
      'Weekday',
      'plan',
      'paid',
      'Country',
      'cost',
    ]);
    expect(screen.getByRole('button', { name: /Technical keys \(2\)/ })).toHaveAttribute(
      'aria-expanded',
      'false',
    );
  });

  it('dims the numbers and states coverage and value counts on each row', () => {
    render(<Harness />);
    openList();

    const plan = screen.getByRole('option', { name: 'plan' });
    expect(plan).toHaveTextContent('4 values');
    expect(plan).toHaveTextContent('90%');
    expect(screen.getByRole('option', { name: 'paid' })).toHaveTextContent('1 value');
    expect(screen.getByRole('option', { name: 'cost' }).querySelector('.text-text-secondary')).not
      .toBeNull();
    expect(screen.getByRole('option', { name: 'Hour of day' })).not.toHaveTextContent('%');
  });

  it('shows 1000+ when the value count is capped', () => {
    render(<Harness />);
    openList();

    expect(screen.getByRole('option', { name: 'cost' })).toHaveTextContent('1000+ values');
  });

  it('shows only what the API gave: no figures without present or distinct', () => {
    render(<Harness withKeys={rankExploreKeys({ fields: { plan: 'string' } })} />);
    openList();

    const plan = screen.getByRole('option', { name: 'plan' });
    expect(plan).not.toHaveTextContent('%');
    expect(plan).not.toHaveTextContent('value');
  });

  it('expands the technical keys on demand', () => {
    render(<Harness />);
    openList();

    fireEvent.click(screen.getByRole('button', { name: /Technical keys/ }));

    expect(optionLabels()).toContain('_user_agent');
    expect(optionLabels()).toContain('ts');
    expect(screen.getByRole('button', { name: /Technical keys/ })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
    expect(screen.getByRole('combobox')).toHaveFocus();
  });

  it('searches the key name, case-insensitively, and drops the empty groups', () => {
    render(<Harness />);
    openList();

    search('PL');

    expect(optionLabels()).toEqual(['plan']);
    expect(screen.queryByRole('group', { name: 'Time' })).toBeNull();
    expect(screen.queryByRole('group', { name: 'Numbers' })).toBeNull();
  });

  it('searches the displayed label of the derived keys too', () => {
    render(<Harness />);
    openList();

    search('hour');

    expect(optionLabels()).toEqual(['Hour of day']);
  });

  it('opens the technical keys when the search finds one', () => {
    render(<Harness />);
    openList();

    search('user_agent');

    expect(optionLabels()).toEqual(['_user_agent']);
    expect(screen.getByRole('button', { name: /Technical keys \(1\)/ })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
  });

  it('says so when no key matches', () => {
    render(<Harness />);
    openList();

    search('zzz');

    expect(screen.queryAllByRole('option')).toHaveLength(0);
    expect(screen.getByRole('status')).toHaveTextContent('No key matches “zzz”.');
    expect(screen.queryByRole('button', { name: /Technical keys/ })).toBeNull();
  });

  it('selects a key on click, closes and gives the focus back', () => {
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    openList();

    fireEvent.click(screen.getByRole('option', { name: 'plan' }));

    expect(onChange).toHaveBeenCalledWith('plan');
    expect(screen.queryByRole('listbox')).toBeNull();
    expect(trigger()).toHaveFocus();
  });

  it('disables a key with its reason and does not pick it', () => {
    const onChange = vi.fn();
    render(<Harness onChange={onChange} disabled={{ plan: 'already used as Cross with' }} />);
    openList();

    const plan = screen.getByRole('option', { name: 'plan' });
    expect(plan).toHaveAttribute('aria-disabled', 'true');
    expect(plan).toHaveTextContent('already used as Cross with');
    fireEvent.click(plan);

    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByRole('listbox')).toBeInTheDocument();
  });

  it('offers a none entry that clears the selection', () => {
    const onChange = vi.fn();
    render(<Harness value={null} noneLabel="None" onChange={onChange} />);

    expect(trigger()).toHaveAttribute('aria-label', 'Show: None');
    openList();
    expect(screen.getAllByRole('option')[0]).toHaveAccessibleName('None');
    expect(screen.getByRole('option', { name: 'None' })).toHaveAttribute('aria-selected', 'true');
    fireEvent.click(screen.getByRole('option', { name: 'Hour of day' }));
    expect(onChange).toHaveBeenCalledWith('hour');

    openList();
    fireEvent.click(screen.getByRole('option', { name: 'None' }));
    expect(onChange).toHaveBeenLastCalledWith(null);
  });

  describe('keyboard', () => {
    it('opens with ArrowDown on the trigger', () => {
      render(<Harness />);

      fireEvent.keyDown(trigger(), { key: 'ArrowDown' });

      expect(screen.getByRole('combobox')).toHaveFocus();
    });

    it('moves the active option with the arrows, Home and End, without moving focus', () => {
      render(<Harness />);
      openList();
      const input = screen.getByRole('combobox');
      expect(activeLabel()).toBe('Hour of day');

      press('ArrowDown');
      expect(activeLabel()).toBe('Weekday');
      press('ArrowDown');
      press('ArrowDown');
      expect(activeLabel()).toBe('paid');
      press('ArrowUp');
      expect(activeLabel()).toBe('plan');
      press('End');
      expect(activeLabel()).toBe('cost');
      press('ArrowDown');
      expect(activeLabel()).toBe('cost');
      press('Home');
      expect(activeLabel()).toBe('Hour of day');
      press('ArrowUp');
      expect(activeLabel()).toBe('Hour of day');
      expect(input).toHaveFocus();
    });

    it('walks into the technical keys once they are open', () => {
      render(<Harness />);
      openList();
      fireEvent.click(screen.getByRole('button', { name: /Technical keys/ }));

      press('End');

      expect(activeLabel()).toBe('ts');
    });

    it('selects the active option with Enter', () => {
      const onChange = vi.fn();
      render(<Harness onChange={onChange} />);
      openList();

      press('ArrowDown');
      press('ArrowDown');
      press('Enter');

      expect(onChange).toHaveBeenCalledWith('plan');
      expect(screen.queryByRole('listbox')).toBeNull();
      expect(trigger()).toHaveFocus();
    });

    it('lets the arrows rest on a disabled key but never selects it', () => {
      const onChange = vi.fn();
      render(<Harness onChange={onChange} disabled={{ weekday: 'already used as Cross with' }} />);
      openList();

      press('ArrowDown');
      expect(activeLabel()).toBe('Weekday');
      press('Enter');

      expect(onChange).not.toHaveBeenCalled();
      expect(screen.getByRole('listbox')).toBeInTheDocument();
    });

    it('goes back to the first match when the search changes, and Enter picks it', () => {
      const onChange = vi.fn();
      render(<Harness onChange={onChange} />);
      openList();
      press('End');

      search('p');
      expect(activeLabel()).toBe('plan');
      press('Enter');

      expect(onChange).toHaveBeenCalledWith('plan');
    });

    it('closes on Escape and gives the focus back, without selecting', () => {
      const onChange = vi.fn();
      render(<Harness onChange={onChange} />);
      openList();

      press('Escape');

      expect(screen.queryByRole('listbox')).toBeNull();
      expect(trigger()).toHaveFocus();
      expect(onChange).not.toHaveBeenCalled();
    });

    it('closes when the focus leaves, so Tab never traps', () => {
      render(<Harness />);
      openList();

      fireEvent.blur(screen.getByRole('combobox'), {
        relatedTarget: screen.getByRole('button', { name: 'after' }),
      });

      expect(screen.queryByRole('listbox')).toBeNull();
    });

    it('stays open when the focus moves inside the control', () => {
      render(<Harness />);
      openList();

      fireEvent.blur(screen.getByRole('combobox'), {
        relatedTarget: screen.getByRole('button', { name: /Technical keys/ }),
      });

      expect(screen.getByRole('listbox')).toBeInTheDocument();
    });
  });

  it('renders in French', async () => {
    await act(async () => {
      await i18n.changeLanguage('fr');
    });
    render(<Harness disabled={{ plan: 'déjà utilisée dans Afficher' }} />);
    openList();

    expect(screen.getByRole('combobox')).toHaveAttribute('aria-label', 'Rechercher une clé');
    expect(screen.getByRole('combobox')).toHaveAttribute('placeholder', 'Rechercher parmi 8 clés');
    expect(screen.getByRole('group', { name: 'Temps' })).toBeInTheDocument();
    expect(screen.getByRole('group', { name: 'Attributs' })).toHaveTextContent(
      'valeurs · couverture',
    );
    expect(screen.getByRole('group', { name: 'Nombres' })).toHaveTextContent(
      'chaque valeur devient sa propre barre',
    );
    expect(screen.getByRole('option', { name: 'plan' })).toHaveTextContent('4 valeurs');
    expect(screen.getByRole('option', { name: 'paid' })).toHaveTextContent('1 valeur');
    expect(screen.getByRole('option', { name: 'cost' })).toHaveTextContent('1000+ valeurs');
    expect(screen.getByRole('button', { name: /Clés techniques \(2\)/ })).toBeInTheDocument();
    search('zzz');
    expect(screen.getByRole('status')).toHaveTextContent('Aucune clé ne correspond à « zzz ».');
  });

  it('counts the keys in the English search placeholder', () => {
    render(<Harness />);
    openList();

    expect(screen.getByRole('combobox')).toHaveAttribute('placeholder', 'Search 8 keys');
  });

  it('says coverage is over the sampled events, not a global figure', () => {
    render(<Harness sampleSize={1000} />);
    openList();

    expect(screen.getByRole('option', { name: 'plan' })).toHaveAccessibleDescription(
      /present in 90% of the last 1000 events/,
    );
    expect(screen.getByText('Coverage and value counts come from the last 1000 events.')).toBeInTheDocument();
  });

  it('wires the technical toggle to the group it expands', () => {
    render(<Harness />);
    openList();

    const toggle = screen.getByRole('button', { name: /Technical keys/ });
    const controlled = document.getElementById(toggle.getAttribute('aria-controls') as string);
    expect(controlled).not.toBeNull();
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(controlled).toHaveAttribute('hidden');

    fireEvent.click(toggle);

    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(controlled).not.toHaveAttribute('hidden');
    expect(controlled?.querySelectorAll('[role="option"]')).toHaveLength(2);
  });

  it('opens as a bottom sheet on narrow screens instead of clipping', () => {
    render(<Harness />);
    openList();

    const panel = screen.getByRole('listbox').parentElement as HTMLElement;
    expect(panel).toHaveClass('fixed', 'inset-x-2', 'bottom-2', 'sm:absolute', 'sm:w-80');
  });
});
