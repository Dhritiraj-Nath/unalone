import React, { useMemo, useState } from 'react';
import {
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
import { LiveMeetupMap } from '../components/LiveMeetupMap';
import { LoadingCards } from '../components/LoadingCards';
import { MeetupCard } from '../components/MeetupCard';
import { OfflineBanner } from '../components/OfflineBanner';
import { PillButton } from '../components/PillButton';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { SAMPLE_AREAS } from '../data/mockData';
import { useTheme } from '../hooks/useTheme';
import { MainTabParamList, RootStackParamList } from '../navigation/types';
import { Meetup } from '../types/unalone';

type Props = CompositeScreenProps<
  BottomTabScreenProps<MainTabParamList, 'Discover'>,
  NativeStackScreenProps<RootStackParamList>
>;

export function DiscoverScreen({ navigation }: Props) {
  const { meetups, preview, isUserBlocked, setPreviewFlag, triggerLocationRetry } =
    useApp();
  const theme = useTheme(preview.themeOverride);

  const [viewMode, setViewMode] = useState<'map' | 'list'>('map');
  const [selectedMeetupId, setSelectedMeetupId] = useState<string | null>(null);
  const [areaQuery, setAreaQuery] = useState('');
  const [locationRequested, setLocationRequested] = useState(false);

  const visibleMeetups = useMemo<Meetup[]>(() => {
    if (preview.forceEmptyNearby) return [];
    const normalized = areaQuery.trim().toLowerCase();
    return meetups.filter((m) => {
      if (m.status !== 'active') return false;
      if (isUserBlocked(m.creator_id)) return false;
      if (!normalized) return true;
      return (
        m.approximate_area.toLowerCase().includes(normalized) ||
        m.title.toLowerCase().includes(normalized) ||
        m.activity_category.toLowerCase().includes(normalized)
      );
    });
  }, [meetups, areaQuery, isUserBlocked, preview.forceEmptyNearby]);

  const highlightedMeetup = useMemo(() => {
    if (!selectedMeetupId) return null;
    return visibleMeetups.find((m) => m.id === selectedMeetupId) ?? null;
  }, [visibleMeetups, selectedMeetupId]);

  const openMeetup = (meetupId: string) => {
    navigation.navigate('MeetupDetails', { meetupId });
  };

  const handleRequestLocation = () => {
    // Permissions are requested only when the person taps this button.
    setLocationRequested(true);
    triggerLocationRetry();
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['top']}
    >
      <ScrollView
        contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}
        keyboardShouldPersistTaps="handled"
      >
        {/* Header */}
        <View style={styles.headerRow}>
          <View style={styles.flex}>
            <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
              Discover
            </Text>
            <Text
              style={[
                theme.typography.caption,
                { color: theme.colors.textSecondary, marginTop: 2 },
              ]}
            >
              Nearby public meetups · Exact venue shared after you join
            </Text>
          </View>
        </View>

        {preview.isOffline ? (
          <View style={{ marginTop: theme.spacing.sm }}>
            <OfflineBanner
              message="You’re offline. Showing the last loaded meetups."
              onRetry={() => setPreviewFlag('isOffline', false)}
            />
          </View>
        ) : null}

        {/* Map / List toggle — full accessible alternative to the map */}
        <View
          accessibilityRole="tablist"
          style={[
            styles.toggleBar,
            {
              backgroundColor: theme.colors.card,
              borderColor: theme.colors.border,
              borderWidth: 2.5,
              borderRadius: theme.radii.pill,
              marginTop: theme.spacing.sm,
              padding: theme.spacing.tight,
            },
            theme.cardShadow,
          ]}
        >
          {(['map', 'list'] as const).map((mode) => {
            const active = viewMode === mode;
            return (
              <Pressable
                key={mode}
                onPress={() => setViewMode(mode)}
                accessibilityRole="tab"
                accessibilityState={{ selected: active }}
                accessibilityLabel={mode === 'map' ? 'Map view' : 'List view'}
                style={[
                  styles.toggleItem,
                  {
                    minHeight: theme.minTouchTarget,
                    borderRadius: theme.radii.pill,
                    backgroundColor: active ? theme.colors.card : 'transparent',
                  },
                  active ? theme.cardShadow : undefined,
                ]}
              >
                <Ionicons
                  name={mode === 'map' ? 'map-outline' : 'list-outline'}
                  size={18}
                  color={active ? theme.colors.accent : theme.colors.textSecondary}
                  style={{ marginRight: 6 }}
                  accessibilityElementsHidden
                  importantForAccessibility="no"
                />
                <Text
                  style={[
                    theme.typography.label,
                    { color: active ? theme.colors.text : theme.colors.textSecondary },
                  ]}
                >
                  {mode === 'map' ? 'Map' : 'List'}
                </Text>
              </Pressable>
            );
          })}
        </View>

        {/* Location declined state: calm manual area search */}
        {preview.locationDeclined ? (
          <WarmCard
            style={{ marginTop: theme.spacing.sm }}
            accessibilityLabel="Location access declined. Search by area instead."
          >
            <View style={styles.rowCenter}>
              <Ionicons
                name="location-outline"
                size={20}
                color={theme.colors.accent}
                style={{ marginRight: 8 }}
              />
              <Text style={[theme.typography.label, { color: theme.colors.text, flex: 1 }]}>
                No location? Search by neighborhood
              </Text>
            </View>
            <Text
              style={[
                theme.typography.caption,
                { color: theme.colors.textSecondary, marginTop: theme.spacing.tight },
              ]}
            >
              Type a neighborhood or tap one below to browse nearby public meetups.
            </Text>
            <View
              style={[
                styles.searchRow,
                { marginTop: theme.spacing.xs, borderColor: theme.colors.border },
              ]}
            >
              <Ionicons
                name="search-outline"
                size={18}
                color={theme.colors.textSecondary}
                style={{ marginRight: 8 }}
              />
              <TextInput
                value={areaQuery}
                onChangeText={setAreaQuery}
                placeholder="Search area (e.g. Indiranagar)"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.searchInput,
                  { color: theme.colors.text },
                ]}
                accessibilityLabel="Manual area search"
              />
              {areaQuery ? (
                <Pressable
                  onPress={() => setAreaQuery('')}
                  accessibilityRole="button"
                  accessibilityLabel="Clear area search"
                  style={styles.iconHit}
                >
                  <Ionicons name="close-circle" size={18} color={theme.colors.textSecondary} />
                </Pressable>
              ) : null}
            </View>
            <ScrollView
              horizontal
              showsHorizontalScrollIndicator={false}
              contentContainerStyle={styles.areaChips}
            >
              {SAMPLE_AREAS.map((area) => {
                const selected = areaQuery.toLowerCase() === area.toLowerCase();
                return (
                  <Pressable
                    key={area}
                    onPress={() => setAreaQuery(selected ? '' : area)}
                    accessibilityRole="button"
                    accessibilityState={{ selected }}
                    style={[
                      styles.areaChip,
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
                        { color: selected ? theme.colors.accent : theme.colors.text },
                      ]}
                    >
                      {area}
                    </Text>
                  </Pressable>
                );
              })}
            </ScrollView>
          </WarmCard>
        ) : (
          <View style={[styles.searchBarRow, { marginTop: theme.spacing.sm }]}>
            <View
              style={[
                styles.searchInline,
                {
                  backgroundColor: theme.colors.card,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.pill,
                  minHeight: theme.minTouchTarget,
                },
              ]}
            >
              <Ionicons
                name="search-outline"
                size={18}
                color={theme.colors.textSecondary}
                style={{ marginRight: 8 }}
              />
              <TextInput
                value={areaQuery}
                onChangeText={setAreaQuery}
                placeholder="Filter by area or activity"
                placeholderTextColor={theme.colors.textSecondary}
                style={[
                  theme.typography.body,
                  styles.searchInput,
                  { color: theme.colors.text },
                ]}
                accessibilityLabel="Filter meetups by area or activity"
              />
              {areaQuery ? (
                <Pressable
                  onPress={() => setAreaQuery('')}
                  accessibilityRole="button"
                  accessibilityLabel="Clear filter"
                  style={styles.iconHit}
                >
                  <Ionicons name="close-circle" size={18} color={theme.colors.textSecondary} />
                </Pressable>
              ) : null}
            </View>
            {!locationRequested ? (
              <Pressable
                onPress={handleRequestLocation}
                accessibilityRole="button"
                accessibilityLabel="Use approximate location"
                accessibilityHint="Asks for approximate location only when you tap"
                style={[
                  styles.locButton,
                  {
                    minHeight: theme.minTouchTarget,
                    minWidth: theme.minTouchTarget,
                    borderRadius: theme.radii.pill,
                    backgroundColor: theme.colors.accentSoft,
                  },
                ]}
              >
                <Ionicons name="navigate-outline" size={20} color={theme.colors.accent} />
              </Pressable>
            ) : null}
          </View>
        )}

        {/* Loading placeholder cards */}
        {preview.isLoadingMeetups ? (
          <View style={{ marginTop: theme.spacing.sm }}>
            <LoadingCards count={3} />
          </View>
        ) : visibleMeetups.length === 0 ? (
          /* Empty state: "Nothing here yet. Start one?" */
          <WarmCard style={[styles.emptyCard, { marginTop: theme.spacing.md }]}>
            <View
              style={[
                styles.emptyCircle,
                { backgroundColor: theme.colors.accentSoft },
              ]}
              accessibilityElementsHidden
              importantForAccessibility="no"
            >
              <Ionicons name="compass-outline" size={28} color={theme.colors.accent} />
            </View>
            <Text
              style={[
                theme.typography.sectionTitle,
                { color: theme.colors.text, textAlign: 'center', marginTop: theme.spacing.xs },
              ]}
            >
              Nothing here yet. Start one?
            </Text>
            <Text
              style={[
                theme.typography.body,
                {
                  color: theme.colors.textSecondary,
                  textAlign: 'center',
                  marginTop: theme.spacing.tight,
                },
              ]}
            >
              {areaQuery
                ? `No active meetups matched “${areaQuery}”. Try another area or host a small public meetup.`
                : 'Quiet around here right now. A simple chai or park walk is a great way to start.'}
            </Text>
            <PillButton
              label="Start a meetup"
              iconName="add-circle-outline"
              onPress={() => navigation.navigate('Create')}
              style={{ marginTop: theme.spacing.sm, alignSelf: 'center' }}
            />
          </WarmCard>
        ) : (
          <>
            {/* Interactive live street map with auto-zoom & directional arrows */}
            {viewMode === 'map' && !preview.locationDeclined ? (
              <View style={{ marginTop: theme.spacing.sm }}>
                <LiveMeetupMap
                  meetups={visibleMeetups}
                  selectedMeetupId={highlightedMeetup?.id ?? null}
                  onSelectMeetup={(id) => setSelectedMeetupId(id)}
                />

                {highlightedMeetup ? (
                  <View style={{ marginTop: theme.spacing.sm }}>
                    <Text
                      style={[
                        theme.typography.caption,
                        { color: theme.colors.textSecondary, marginBottom: theme.spacing.tight },
                      ]}
                    >
                      Selected hotspot
                    </Text>
                    <MeetupCard
                      meetup={highlightedMeetup}
                      showPrivacyLine
                      onPress={() => openMeetup(highlightedMeetup.id)}
                    />
                  </View>
                ) : null}
              </View>
            ) : null}

            {/* Nearby meetup list (also serves as full alternative to the map) */}
            <View style={{ marginTop: theme.spacing.sm }}>
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginBottom: theme.spacing.xs },
                ]}
              >
                Nearby meetups
              </Text>
              {visibleMeetups.map((meetup) => (
                <MeetupCard
                  key={meetup.id}
                  meetup={meetup}
                  showPrivacyLine
                  onPress={() => openMeetup(meetup.id)}
                />
              ))}
            </View>
          </>
        )}
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  scroll: { paddingBottom: 32 },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
  },
  toggleBar: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  toggleItem: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
  },
  searchBarRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  searchInline: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 2.5,
    paddingHorizontal: 14,
  },
  searchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 2.5,
    borderRadius: 4,
    paddingHorizontal: 12,
    minHeight: 48,
  },
  searchInput: {
    flex: 1,
    paddingVertical: 8,
  },
  iconHit: {
    minWidth: 48,
    minHeight: 48,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: -8,
  },
  locButton: {
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 2.5,
    borderColor: '#111111',
  },
  areaChips: {
    paddingTop: 10,
    gap: 8,
  },
  areaChip: {
    borderWidth: 2,
    paddingHorizontal: 14,
    justifyContent: 'center',
    alignItems: 'center',
  },
  rowCenter: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  mapCanvas: {
    height: 236,
    overflow: 'hidden',
    position: 'relative',
    borderWidth: StyleSheet.hairlineWidth,
  },
  mapPark: {
    position: 'absolute',
    borderRadius: 28,
    opacity: 0.9,
  },
  mapWater: {
    position: 'absolute',
    borderRadius: 24,
    opacity: 0.85,
  },
  mapRoadHorizontal: {
    position: 'absolute',
    left: 0,
    right: 0,
    height: 10,
    transform: [{ rotate: '-6deg' }],
  },
  mapRoadVertical: {
    position: 'absolute',
    top: 0,
    bottom: 0,
    width: 10,
    transform: [{ rotate: '8deg' }],
  },
  hotspotHit: {
    position: 'absolute',
    width: 48,
    height: 48,
    marginLeft: -24,
    marginTop: -24,
    alignItems: 'center',
    justifyContent: 'center',
  },
  hotspotOuter: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
  },
  hotspotInner: {
    width: 16,
    height: 16,
    borderRadius: 8,
  },
  mapFootnote: {
    position: 'absolute',
    left: 12,
    bottom: 12,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 10,
    paddingVertical: 6,
  },
  emptyCard: {
    alignItems: 'center',
    paddingVertical: 28,
    paddingHorizontal: 20,
  },
  emptyCircle: {
    width: 56,
    height: 56,
    borderRadius: 28,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
