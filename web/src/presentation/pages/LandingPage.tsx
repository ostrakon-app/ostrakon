import React from 'react';
import { FeaturesGrid } from './landing/FeaturesGrid';
import { HeroSection } from './landing/HeroSection';
import { PricingSection } from './landing/PricingSection';
import { StatsRow } from './landing/StatsRow';

export const LandingPage: React.FC = () => {
  return (
    <>
      <HeroSection />
      <StatsRow />
      <FeaturesGrid />
      <PricingSection />
    </>
  );
};
