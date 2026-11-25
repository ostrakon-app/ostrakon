import { useQuery } from '@tanstack/react-query';
import { motion, useInView, useMotionValue, useSpring } from 'motion/react';
import React, { useEffect, useRef, useState } from 'react';
import { publicTriggerApi } from '../../../infrastructure/api/publicTriggerApi';

function useLandingStats() {
  return useQuery({
    queryKey: ['landingStats'],
    queryFn: async () => {
      const data = await publicTriggerApi.list({ limit: 100 });
      const totalEvents = data.triggers.reduce((sum, t) => sum + t.totalEvents, 0);
      return {
        triggerCount: data.total,
        totalEvents,
      };
    },
    staleTime: 2 * 60 * 1000,
  });
}

interface StatItem {
  value: number;
  suffix: string;
  prefix?: string;
  label: string;
  isLoading: boolean;
}

function AnimatedNumber({ value, suffix, prefix }: { value: number; suffix: string; prefix?: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const motionValue = useMotionValue(0);
  const springValue = useSpring(motionValue, { duration: 1800, bounce: 0 });
  const isInView = useInView(ref, { once: true, margin: '-80px' });
  const [display, setDisplay] = useState('0');

  useEffect(() => {
    if (isInView) {
      motionValue.set(value);
    }
  }, [isInView, motionValue, value]);

  useEffect(() => {
    const unsubscribe = springValue.on('change', (latest) => {
      const formatted = value % 1 === 0
        ? Math.floor(latest).toLocaleString()
        : latest.toFixed(1);
      setDisplay(formatted);
    });
    return unsubscribe;
  }, [springValue, value]);

  return (
    <span ref={ref} className="tabular-nums">
      {prefix}{display}{suffix}
    </span>
  );
}

export function StatsRow() {
  const { data: landingStats } = useLandingStats();

  const stats: StatItem[] = [
    {
      value: landingStats?.totalEvents ?? 0,
      suffix: '+',
      label: 'Events tracked',
      isLoading: !landingStats,
    },
    { value: 99.9, suffix: '%', label: 'Uptime', isLoading: false },
    { value: 10, suffix: 'ms', prefix: '<', label: 'Latency', isLoading: false },
    {
      value: landingStats?.triggerCount ?? 0,
      suffix: '',
      label: 'Public triggers',
      isLoading: !landingStats,
    },
  ];

  return (
    <section className="px-4 py-16 max-w-7xl mx-auto w-full">
      <div className="grid grid-cols-2 md:grid-cols-4 gap-6">
        {stats.map((stat, i) => (
          <motion.div
            key={i}
            initial={{ opacity: 0, y: 16 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true, margin: '-60px' }}
            transition={{ duration: 0.5, delay: i * 0.08 }}
            className="flex flex-col items-center text-center"
          >
            <p className="text-5xl font-display font-bold text-text-primary leading-tight">
              {stat.isLoading ? (
                <span className="tabular-nums">—</span>
              ) : (
                <AnimatedNumber
                  value={stat.value}
                  suffix={stat.suffix}
                  prefix={stat.prefix}
                />
              )}
            </p>
            <p className="text-text-secondary text-sm mt-1 font-sans">
              {stat.label}
            </p>
          </motion.div>
        ))}
      </div>
    </section>
  );
}
