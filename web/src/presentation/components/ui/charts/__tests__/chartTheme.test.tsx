import { render, screen } from '@testing-library/react';
import React from 'react';
import { vi } from 'vitest';
import { AreaChart } from '../AreaChart';
import { Bars } from '../Bars';
import { CHART_TOOLTIP_PROPS } from '../chartTheme';
import { DonutChart } from '../DonutChart';
import { LineChart } from '../LineChart';
import { StackedBars } from '../StackedBars';

const tooltipProps: Record<string, unknown>[] = [];

// Recharts renders nothing without a measured size, so walk the element tree handed to the
// container and collect the props of every Tooltip element.
const collectTooltips = (node: React.ReactNode, Tooltip: unknown): void => {
  React.Children.forEach(node, (child) => {
    if (!React.isValidElement<{ children?: React.ReactNode }>(child)) return;
    if (child.type === Tooltip) tooltipProps.push(child.props as Record<string, unknown>);
    collectTooltips(child.props.children, Tooltip);
  });
};

vi.mock('recharts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('recharts')>();
  return {
    ...actual,
    ResponsiveContainer: ({ children }: { children: React.ReactNode }) => {
      collectTooltips(children, actual.Tooltip);
      return null;
    },
  };
});

describe('chart tooltip theme', () => {
  beforeEach(() => {
    tooltipProps.length = 0;
  });

  it('sets item and label text colours from tokens', () => {
    expect(CHART_TOOLTIP_PROPS.itemStyle.color).toBe('var(--color-text-primary)');
    expect(CHART_TOOLTIP_PROPS.labelStyle.color).toBe('var(--color-text-secondary)');
    expect(CHART_TOOLTIP_PROPS.contentStyle.backgroundColor).toBe('var(--color-surface-elevated)');
  });

  it.each([
    ['Bars', <Bars key="b" data={[{ label: 'a', value: 1 }]} />],
    ['LineChart', <LineChart key="l" data={[{ label: 'a', value: 1 }]} />],
    ['AreaChart', <AreaChart key="a" data={[{ label: 'a', value: 1 }]} />],
    ['DonutChart', <DonutChart key="d" data={[{ label: 'a', value: 1, color: 'red' }]} />],
  ])('%s applies the shared tooltip props', (_name, element) => {
    render(element);

    expect(tooltipProps.length).toBeGreaterThan(0);
    for (const props of tooltipProps) {
      expect(props.contentStyle).toBe(CHART_TOOLTIP_PROPS.contentStyle);
      expect(props.itemStyle).toBe(CHART_TOOLTIP_PROPS.itemStyle);
      expect(props.labelStyle).toBe(CHART_TOOLTIP_PROPS.labelStyle);
    }
  });

  it('StackedBars applies the shared tooltip props', () => {
    render(
      <StackedBars
        data={[{ label: 'a', x: 1 }] as never}
        series={[{ key: 'x', label: 'x', color: 'red' }] as never}
      />,
    );

    expect(tooltipProps.length).toBeGreaterThan(0);
    for (const props of tooltipProps) {
      expect(props.itemStyle).toBe(CHART_TOOLTIP_PROPS.itemStyle);
      expect(props.labelStyle).toBe(CHART_TOOLTIP_PROPS.labelStyle);
    }
  });

  it('donut legend exposes the full label in a title', () => {
    render(<DonutChart data={[{ label: 'anthropic-long-name', value: 1, color: 'red' }]} />);

    expect(screen.getByTitle('anthropic-long-name')).toHaveClass('truncate');
  });
});
