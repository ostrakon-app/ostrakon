import { motion } from 'motion/react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { Badge } from '@/components/ui/badge';
import { events, track } from '@/lib/umami';
import { GlobalClickerDemo } from './GlobalClickerDemo';

const containerVariants = {
  hidden: {},
  visible: { transition: { staggerChildren: 0.1 } },
};

const itemVariants = {
  hidden: { opacity: 0, y: 24 },
  visible: {
    opacity: 1,
    y: 0,
    transition: { duration: 0.6, ease: [0.22, 1, 0.36, 1] as [number, number, number, number] },
  },
};

export function HeroSection() {
  const navigate = useNavigate();
  const { t } = useTranslation('common');

  return (
    <section className="relative min-h-screen flex flex-col items-center justify-center overflow-hidden bg-background">
      {/* Radial glow */}
      <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,color-mix(in_srgb,var(--color-primary)_15%,transparent),transparent_70%)] pointer-events-none" />

      {/* Grid pattern */}
      <div
        className="absolute inset-0 opacity-[0.03] pointer-events-none"
        style={{
          backgroundImage: `url("data:image/svg+xml,%3Csvg width='60' height='60' viewBox='0 0 60 60' xmlns='http://www.w3.org/2000/svg'%3E%3Cg fill='none' fill-rule='evenodd'%3E%3Cg fill='%23ffffff' fill-opacity='1'%3E%3Cpath d='M36 34v-4h-2v4h-4v2h4v4h2v-4h4v-2h-4zm0-30V0h-2v4h-4v2h4v4h2V6h4V4h-4zM6 34v-4H4v4H0v2h4v4h2v-4h4v-2H6zM6 4V0H4v4H0v2h4v4h2V6h4V4H6z'/%3E%3C%2Fg%3E%3C%2Fg%3E%3C%2Fsvg%3E")`,
        }}
      />

      {/* Gradient orbs */}
      <div className="absolute -top-40 -right-40 w-[500px] h-[500px] bg-primary/20 rounded-full blur-[120px] pointer-events-none" />
      <div className="absolute top-1/2 -left-40 w-[400px] h-[400px] bg-primary/10 rounded-full blur-[100px] pointer-events-none" />

      <motion.div
        className="relative z-10 max-w-3xl text-center px-6 flex flex-col items-center gap-6"
        variants={containerVariants}
        initial="hidden"
        animate="visible"
      >
        {/* Badge */}
        <motion.div variants={itemVariants}>
          <Badge
            variant="outline"
            className="flex items-center gap-2 px-3 py-1.5 text-sm font-medium text-text-secondary border-border"
          >
            <span className="inline-block w-2 h-2 rounded-full bg-accent-live animate-pulse" />
            {t('landing.hero.badge')}
          </Badge>
        </motion.div>

        {/* Headline */}
        <motion.h1
          variants={itemVariants}
          className="font-display text-5xl md:text-7xl font-bold text-text-primary leading-tight tracking-tight"
        >
          {t('landing.hero.headline1')}{' '}
          <span className="text-primary-text">{t('landing.hero.headlineHighlight')}</span>
        </motion.h1>

        {/* Subtitle */}
        <motion.p
          variants={itemVariants}
          className="text-text-secondary text-lg md:text-xl max-w-xl leading-relaxed"
        >
          {t('landing.hero.subtitle')}
        </motion.p>

        {/* CTA buttons */}
        <motion.div variants={itemVariants} className="flex flex-col sm:flex-row items-center gap-3">
          <button
            onClick={() => { track(events.ctaGetStarted); navigate('/auth/generate'); }}
            className="px-7 py-3.5 rounded-md bg-primary hover:bg-primary/90 text-primary-fg font-semibold text-sm transition-all active:scale-95"
          >
            {t('landing.hero.getStarted')}
          </button>
          <button
            onClick={() => navigate('/explore')}
            className="px-7 py-3.5 rounded-md border border-border text-text-secondary hover:text-text-primary hover:border-border-hover text-sm font-medium transition-colors"
          >
            {t('landing.hero.explorePublic')}
          </button>
        </motion.div>

        {/* Live demo */}
        <motion.div variants={itemVariants} className="w-full max-w-lg">
          <GlobalClickerDemo />
        </motion.div>
      </motion.div>
    </section>
  );
}
