import React, { useState } from 'react';
import {
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { CompositeScreenProps } from '@react-navigation/native';
import { BottomTabScreenProps } from '@react-navigation/bottom-tabs';
import { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Ionicons } from '@expo/vector-icons';
import { PillButton } from '../components/PillButton';
import { StatusBadge } from '../components/StatusBadge';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import {
  ACTIVITY_CATEGORIES,
  LANGUAGE_OPTIONS,
  SAMPLE_AREAS,
} from '../data/mockData';
import { useTheme } from '../hooks/useTheme';
import { MainTabParamList, RootStackParamList } from '../navigation/types';
import { MeetupMode } from '../types/unalone';

type Props = CompositeScreenProps<
  BottomTabScreenProps<MainTabParamList, 'Create'>,
  NativeStackScreenProps<RootStackParamList>
>;

const STEP_TITLES = ['Activity', 'Venue', 'People & mode', 'Review'] as const;

export function CreateMeetupScreen({ navigation }: Props) {
  const { createMeetup, preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const [step, setStep] = useState(0);
  const [activity, setActivity] = useState(ACTIVITY_CATEGORIES[0]);
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [languages, setLanguages] = useState<string[]>(['English']);

  const [approxArea, setApproxArea] = useState('');
  const [venueName, setVenueName] = useState('');
  const [venueAddress, setVenueAddress] = useState('');
  const [venueNote, setVenueNote] = useState('');
  const [startTime, setStartTime] = useState('');

  const [mode, setMode] = useState<MeetupMode>('open');
  const [capacity, setCapacity] = useState(4);
  const [error, setError] = useState<string | null>(null);

  const toggleLanguage = (lang: string) => {
    setLanguages((prev) =>
      prev.includes(lang)
        ? prev.length > 1
          ? prev.filter((item) => item !== lang)
          : prev
        : [...prev, lang]
    );
  };

  const resetForm = () => {
    setStep(0);
    setActivity(ACTIVITY_CATEGORIES[0]);
    setTitle('');
    setDescription('');
    setLanguages(['English']);
    setApproxArea('');
    setVenueName('');
    setVenueAddress('');
    setVenueNote('');
    setStartTime('');
    setMode('open');
    setCapacity(4);
    setError(null);
  };

  const handleNext = () => {
    setError(null);
    if (step === 0) {
      if (!title.trim()) {
        setError('Give your meetup a short, warm title.');
        return;
      }
      if (!description.trim()) {
        setError('Add a sentence or two about what you’ll do together.');
        return;
      }
    }
    if (step === 1) {
      if (!approxArea.trim()) {
        setError('Add an approximate area shown before people join.');
        return;
      }
      if (!venueName.trim() || !venueAddress.trim()) {
        setError('Please include the public venue name and address for members.');
        return;
      }
    }
    setStep((s) => Math.min(3, s + 1));
  };

  const handleBack = () => {
    setError(null);
    setStep((s) => Math.max(0, s - 1));
  };

  const handlePublish = () => {
    const created = createMeetup({
      title,
      description,
      activity_category: activity,
      approximate_area: approxArea,
      exact_venue: {
        name: venueName,
        address: venueAddress,
        note: venueNote,
      },
      mode,
      max_capacity: capacity,
      languages,
      start_time: startTime,
    });
    resetForm();
    navigation.navigate('MeetupRoom', { meetupId: created.id });
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['top']}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}
      >
        <ScrollView
          contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}
          keyboardShouldPersistTaps="handled"
        >
          <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
            Create meetup
          </Text>
          <Text
            style={[
              theme.typography.caption,
              { color: theme.colors.textSecondary, marginTop: 2 },
            ]}
            accessibilityRole="text"
          >
            Step {step + 1} of 4 · {STEP_TITLES[step]}
          </Text>

          {/* Progress bar */}
          <View
            style={styles.progressRow}
            accessible
            accessibilityRole="progressbar"
            accessibilityValue={{ min: 1, max: 4, now: step + 1 }}
          >
            {STEP_TITLES.map((label, idx) => (
              <View
                key={label}
                style={[
                  styles.progressSegment,
                  {
                    backgroundColor:
                      idx <= step ? theme.colors.accent : theme.colors.border,
                  },
                ]}
              />
            ))}
          </View>

          {step === 0 ? (
            <WarmCard>
              <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
                What would you like to do?
              </Text>

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Activity
              </Text>
              <View style={styles.chipRow}>
                {ACTIVITY_CATEGORIES.map((item) => {
                  const selected = activity === item;
                  return (
                    <Pressable
                      key={item}
                      onPress={() => setActivity(item)}
                      accessibilityRole="radio"
                      accessibilityState={{ checked: selected }}
                      style={[
                        styles.chip,
                        {
                          minHeight: theme.minTouchTarget,
                          borderRadius: theme.radii.pill,
                          backgroundColor: selected
                            ? theme.colors.accentSoft
                            : theme.colors.background,
                          borderColor: selected
                            ? theme.colors.accent
                            : theme.colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          theme.typography.caption,
                          {
                            color: selected
                              ? theme.colors.accent
                              : theme.colors.text,
                          },
                        ]}
                      >
                        {item}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Title
              </Text>
              <TextInput
                value={title}
                onChangeText={setTitle}
                placeholder="e.g. Saturday morning chai & book swap"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                    minHeight: theme.minTouchTarget,
                  },
                ]}
                accessibilityLabel="Meetup title"
              />

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Description
              </Text>
              <TextInput
                value={description}
                onChangeText={setDescription}
                placeholder="Share the vibe, what to bring, and who’s welcome."
                placeholderTextColor={theme.colors.textSecondary}
                multiline
                style={[
                  theme.typography.body,
                  styles.input,
                  styles.multiline,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                  },
                ]}
                accessibilityLabel="Meetup description"
              />

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Languages (optional)
              </Text>
              <View style={styles.chipRow}>
                {LANGUAGE_OPTIONS.map((lang) => {
                  const selected = languages.includes(lang);
                  return (
                    <Pressable
                      key={lang}
                      onPress={() => toggleLanguage(lang)}
                      accessibilityRole="checkbox"
                      accessibilityState={{ checked: selected }}
                      style={[
                        styles.chip,
                        {
                          minHeight: theme.minTouchTarget,
                          borderRadius: theme.radii.pill,
                          backgroundColor: selected
                            ? theme.colors.accentSoft
                            : theme.colors.background,
                          borderColor: selected
                            ? theme.colors.accent
                            : theme.colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          theme.typography.caption,
                          {
                            color: selected
                              ? theme.colors.accent
                              : theme.colors.text,
                          },
                        ]}
                      >
                        {lang}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>
            </WarmCard>
          ) : null}

          {step === 1 ? (
            <WarmCard>
              <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
                Pick a public venue
              </Text>
              <View
                style={[
                  styles.safetyNote,
                  {
                    backgroundColor: theme.colors.accentSoft,
                    borderRadius: theme.radii.input,
                    marginTop: theme.spacing.xs,
                  },
                ]}
              >
                <Ionicons
                  name="shield-checkmark-outline"
                  size={18}
                  color={theme.colors.accent}
                  style={{ marginRight: 8 }}
                />
                <Text style={[theme.typography.caption, styles.flex, { color: theme.colors.text }]}>
                  Please choose a public place like a cafe, park, or library. Only the approximate area appears before someone joins.
                </Text>
              </View>

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Approximate area (public)
              </Text>
              <TextInput
                value={approxArea}
                onChangeText={setApproxArea}
                placeholder="e.g. Indiranagar · 100 Feet Rd area"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                    minHeight: theme.minTouchTarget,
                  },
                ]}
                accessibilityLabel="Approximate public area"
              />
              <View style={styles.chipRow}>
                {SAMPLE_AREAS.slice(0, 4).map((area) => {
                  const value = `${area} area`;
                  const selected =
                    approxArea.trim().toLowerCase() === value.toLowerCase();
                  return (
                    <Pressable
                      key={area}
                      onPress={() => setApproxArea(value)}
                      accessibilityRole="button"
                      accessibilityState={{ selected }}
                      style={[
                        styles.chip,
                        {
                          minHeight: theme.minTouchTarget,
                          borderRadius: theme.radii.pill,
                          backgroundColor: selected
                            ? theme.colors.accentSoft
                            : theme.colors.background,
                          borderColor: selected
                            ? theme.colors.accent
                            : theme.colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          theme.typography.caption,
                          {
                            color: selected
                              ? theme.colors.accent
                              : theme.colors.text,
                          },
                        ]}
                      >
                        {area}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Exact venue name (hidden until join)
              </Text>
              <TextInput
                value={venueName}
                onChangeText={setVenueName}
                placeholder="e.g. Paper & Kettle Cafe"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                    minHeight: theme.minTouchTarget,
                  },
                ]}
                accessibilityLabel="Exact public venue name"
              />

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Exact address or landmark (hidden until join)
              </Text>
              <TextInput
                value={venueAddress}
                onChangeText={setVenueAddress}
                placeholder="Street, gate, or nearby landmark"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                    minHeight: theme.minTouchTarget,
                  },
                ]}
                accessibilityLabel="Exact venue address"
              />

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                Start time (optional)
              </Text>
              <TextInput
                value={startTime}
                onChangeText={setStartTime}
                placeholder="e.g. Tomorrow, 5:30 PM"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                    minHeight: theme.minTouchTarget,
                  },
                ]}
                accessibilityLabel="Optional start time"
              />

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                How to find you (optional)
              </Text>
              <TextInput
                value={venueNote}
                onChangeText={setVenueNote}
                placeholder="e.g. Outdoor tables by the corner plant"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    color: theme.colors.text,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    borderRadius: theme.radii.input,
                    minHeight: theme.minTouchTarget,
                  },
                ]}
                accessibilityLabel="Optional meeting tip"
              />
            </WarmCard>
          ) : null}

          {step === 2 ? (
            <WarmCard>
              <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
                People & join mode
              </Text>

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                How should people join?
              </Text>

              {(
                [
                  {
                    value: 'open' as MeetupMode,
                    title: 'Open join',
                    desc: 'Anyone eligible can join immediately until spots fill up.',
                    icon: 'enter-outline' as const,
                  },
                  {
                    value: 'approval' as MeetupMode,
                    title: 'Request to join',
                    desc: 'You review and accept or decline each request before sharing the exact venue.',
                    icon: 'hand-left-outline' as const,
                  },
                ] as const
              ).map((item) => {
                const selected = mode === item.value;
                return (
                  <Pressable
                    key={item.value}
                    onPress={() => setMode(item.value)}
                    accessibilityRole="radio"
                    accessibilityState={{ checked: selected }}
                    style={[
                      styles.modeOption,
                      {
                        minHeight: theme.minTouchTarget,
                        borderRadius: theme.radii.card,
                        borderColor: selected
                          ? theme.colors.accent
                          : theme.colors.border,
                        backgroundColor: selected
                          ? theme.colors.accentSoft
                          : theme.colors.background,
                      },
                    ]}
                  >
                    <Ionicons
                      name={item.icon}
                      size={22}
                      color={selected ? theme.colors.accent : theme.colors.textSecondary}
                      style={{ marginRight: 12 }}
                    />
                    <View style={styles.flex}>
                      <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                        {item.title}
                      </Text>
                      <Text
                        style={[
                          theme.typography.caption,
                          { color: theme.colors.textSecondary, marginTop: 2 },
                        ]}
                      >
                        {item.desc}
                      </Text>
                    </View>
                  </Pressable>
                );
              })}

              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.md },
                ]}
              >
                Group size (including you)
              </Text>
              <Text
                style={[
                  theme.typography.caption,
                  { color: theme.colors.textSecondary, marginTop: 2 },
                ]}
              >
                You count as 1 spot. Small groups of 3–6 feel calmest.
              </Text>
              <View style={styles.stepperRow}>
                <Pressable
                  onPress={() => setCapacity((c) => Math.max(2, c - 1))}
                  accessibilityRole="button"
                  accessibilityLabel="Decrease group size"
                  style={[
                    styles.stepperButton,
                    {
                      backgroundColor: theme.colors.surfaceMuted,
                      borderRadius: theme.radii.pill,
                    },
                  ]}
                >
                  <Ionicons name="remove" size={22} color={theme.colors.text} />
                </Pressable>
                <View style={styles.stepperValue} accessible accessibilityLabel={`${capacity} people maximum`}>
                  <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
                    {capacity}
                  </Text>
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                    people max
                  </Text>
                </View>
                <Pressable
                  onPress={() => setCapacity((c) => Math.min(20, c + 1))}
                  accessibilityRole="button"
                  accessibilityLabel="Increase group size"
                  style={[
                    styles.stepperButton,
                    {
                      backgroundColor: theme.colors.surfaceMuted,
                      borderRadius: theme.radii.pill,
                    },
                  ]}
                >
                  <Ionicons name="add" size={22} color={theme.colors.text} />
                </Pressable>
              </View>
            </WarmCard>
          ) : null}

          {step === 3 ? (
            <WarmCard>
              <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
                Review before publishing
              </Text>
              <View style={[styles.reviewBadges, { marginTop: theme.spacing.xs }]}>
                <StatusBadge kind={mode} />
                <View
                  style={[
                    styles.categoryBadge,
                    {
                      backgroundColor: theme.colors.surfaceMuted,
                      borderRadius: theme.radii.pill,
                    },
                  ]}
                >
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                    {activity}
                  </Text>
                </View>
              </View>

              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginTop: theme.spacing.sm },
                ]}
              >
                {title}
              </Text>
              <Text
                style={[
                  theme.typography.body,
                  { color: theme.colors.textSecondary, marginTop: theme.spacing.tight },
                ]}
              >
                {description}
              </Text>

              <View
                style={[
                  styles.reviewBlock,
                  {
                    backgroundColor: theme.colors.background,
                    borderRadius: theme.radii.input,
                    marginTop: theme.spacing.sm,
                  },
                ]}
              >
                <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                  Shown before joining
                </Text>
                <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                  {approxArea}
                </Text>
                <Text
                  style={[
                    theme.typography.caption,
                    { color: theme.colors.textSecondary, marginTop: theme.spacing.xs },
                  ]}
                >
                  Exact venue (shown after joining)
                </Text>
                <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                  {venueName} — {venueAddress}
                </Text>
                {venueNote ? (
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary, marginTop: 2 }]}>
                    Tip: {venueNote}
                  </Text>
                ) : null}
                <Text
                  style={[
                    theme.typography.caption,
                    { color: theme.colors.textSecondary, marginTop: theme.spacing.xs },
                  ]}
                >
                  Group size & languages
                </Text>
                <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                  Up to {capacity} people (you count as 1) · {languages.join(', ')}
                </Text>
                {startTime.trim() ? (
                  <>
                    <Text
                      style={[
                        theme.typography.caption,
                        { color: theme.colors.textSecondary, marginTop: theme.spacing.xs },
                      ]}
                    >
                      Start time
                    </Text>
                    <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                      {startTime}
                    </Text>
                  </>
                ) : null}
              </View>

              <Text
                style={[
                  theme.typography.caption,
                  { color: theme.colors.textSecondary, marginTop: theme.spacing.sm },
                ]}
              >
                Your meetup stays open until you choose to close it.
              </Text>
            </WarmCard>
          ) : null}

          {error ? (
            <View
              accessibilityRole="alert"
              style={[
                styles.errorBox,
                {
                  backgroundColor: theme.colors.dangerBg,
                  borderRadius: theme.radii.input,
                  marginTop: theme.spacing.sm,
                },
              ]}
            >
              <Ionicons
                name="alert-circle-outline"
                size={18}
                color={theme.colors.dangerText}
                style={{ marginRight: 8 }}
              />
              <Text style={[theme.typography.caption, styles.flex, { color: theme.colors.dangerText }]}>
                {error}
              </Text>
            </View>
          ) : null}

          <View style={styles.actionsRow}>
            {step > 0 ? (
              <PillButton
                label="Back"
                variant="outline"
                onPress={handleBack}
                style={styles.backBtn}
              />
            ) : null}
            <View style={styles.flex}>
              {step < 3 ? (
                <PillButton label="Continue" onPress={handleNext} fullWidth />
              ) : (
                <PillButton
                  label="Publish meetup"
                  iconName="checkmark-circle-outline"
                  onPress={handlePublish}
                  fullWidth
                />
              )}
            </View>
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  scroll: { paddingBottom: 36 },
  progressRow: {
    flexDirection: 'row',
    gap: 8,
    marginTop: 12,
    marginBottom: 16,
  },
  progressSegment: {
    flex: 1,
    height: 6,
    borderRadius: 9999,
  },
  chipRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 8,
  },
  chip: {
    borderWidth: 1.5,
    paddingHorizontal: 14,
    justifyContent: 'center',
    alignItems: 'center',
  },
  input: {
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    marginTop: 6,
  },
  multiline: {
    minHeight: 88,
    textAlignVertical: 'top',
  },
  safetyNote: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    padding: 12,
  },
  modeOption: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1.5,
    padding: 14,
    marginTop: 10,
  },
  stepperRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: 16,
    gap: 24,
  },
  stepperButton: {
    width: 48,
    height: 48,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepperValue: {
    alignItems: 'center',
    minWidth: 96,
  },
  reviewBadges: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    flexWrap: 'wrap',
  },
  categoryBadge: {
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  reviewBlock: {
    padding: 14,
  },
  errorBox: {
    flexDirection: 'row',
    alignItems: 'center',
    padding: 12,
  },
  actionsRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    marginTop: 16,
  },
  backBtn: {
    minWidth: 96,
  },
});
