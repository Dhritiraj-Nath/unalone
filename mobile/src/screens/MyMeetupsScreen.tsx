import React, { useMemo, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { CompositeScreenProps } from '@react-navigation/native';
import { BottomTabScreenProps } from '@react-navigation/bottom-tabs';
import { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Ionicons } from '@expo/vector-icons';
import { MeetupCard } from '../components/MeetupCard';
import { PillButton } from '../components/PillButton';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { MainTabParamList, RootStackParamList } from '../navigation/types';

type Props = CompositeScreenProps<
  BottomTabScreenProps<MainTabParamList, 'MyMeetups'>,
  NativeStackScreenProps<RootStackParamList>
>;

type SectionTab = 'hosting' | 'joined' | 'pending' | 'closed';

const TABS: { key: SectionTab; label: string }[] = [
  { key: 'hosting', label: 'Hosting' },
  { key: 'joined', label: 'Joined' },
  { key: 'pending', label: 'Pending' },
  { key: 'closed', label: 'Closed' },
];

export function MyMeetupsScreen({ navigation }: Props) {
  const {
    meetups,
    joinRequests,
    preview,
    confirmMeetup,
    closeMeetup,
  } = useApp();
  const theme = useTheme(preview.themeOverride);
  const [activeTab, setActiveTab] = useState<SectionTab>('hosting');

  const buckets = useMemo(() => {
    return {
      hosting: meetups.filter(
        (m) => m.status === 'active' && m.membership_status === 'creator'
      ),
      joined: meetups.filter(
        (m) => m.status === 'active' && m.membership_status === 'joined'
      ),
      pending: meetups.filter(
        (m) => m.status === 'active' && m.membership_status === 'pending'
      ),
      closed: meetups.filter(
        (m) =>
          m.status === 'closed' &&
          (m.membership_status === 'creator' || m.membership_status === 'joined')
      ),
    };
  }, [meetups]);

  const list = buckets[activeTab];

  const getPendingRequestCount = (meetupId: string) =>
    (joinRequests[meetupId] ?? []).filter((r) => r.status === 'pending').length;

  const openMeetup = (meetupId: string, membershipStatus: string) => {
    if (membershipStatus === 'creator' || membershipStatus === 'joined') {
      navigation.navigate('MeetupRoom', { meetupId });
    } else {
      navigation.navigate('MeetupDetails', { meetupId });
    }
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['top']}
    >
      <ScrollView contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}>
        <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
          My Meetups
        </Text>
        <Text
          style={[
            theme.typography.caption,
            { color: theme.colors.textSecondary, marginTop: 2 },
          ]}
        >
          Your active rooms, pending requests, and past gatherings.
        </Text>

        {/* Segmented tabs */}
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          contentContainerStyle={[styles.tabScroll, { marginTop: theme.spacing.sm }]}
        >
          <View accessibilityRole="tablist" style={styles.tabBar}>
            {TABS.map((tab) => {
              const selected = activeTab === tab.key;
              return (
                <Pressable
                  key={tab.key}
                  onPress={() => setActiveTab(tab.key)}
                  accessibilityRole="tab"
                  accessibilityState={{ selected }}
                  style={[
                    styles.tabChip,
                    {
                      minHeight: theme.minTouchTarget,
                      borderRadius: theme.radii.pill,
                      backgroundColor: selected
                        ? theme.colors.accent
                        : theme.colors.card,
                      borderColor: selected
                        ? theme.colors.accent
                        : theme.colors.border,
                    },
                  ]}
                >
                  <Text
                    style={[
                      theme.typography.label,
                      {
                        color: selected
                          ? theme.colors.textOnAccent
                          : theme.colors.text,
                      },
                    ]}
                  >
                    {tab.label}
                  </Text>
                </Pressable>
              );
            })}
          </View>
        </ScrollView>

        <View style={{ marginTop: theme.spacing.sm }}>
          {list.length === 0 ? (
            <WarmCard style={styles.emptyCard}>
              <Ionicons
                name={
                  activeTab === 'closed'
                    ? 'archive-outline'
                    : activeTab === 'pending'
                      ? 'time-outline'
                      : 'calendar-outline'
                }
                size={28}
                color={theme.colors.accent}
                accessibilityElementsHidden
                importantForAccessibility="no"
              />
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginTop: theme.spacing.xs, textAlign: 'center' },
                ]}
              >
                {activeTab === 'hosting'
                  ? 'Not hosting any right now'
                  : activeTab === 'joined'
                    ? 'No joined meetups yet'
                    : activeTab === 'pending'
                      ? 'No pending requests'
                      : 'No closed meetups yet'}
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
                {activeTab === 'hosting'
                  ? 'Want to gather a couple of people for coffee or a walk?'
                  : activeTab === 'joined'
                    ? 'Browse Discover whenever you feel like saying hello.'
                    : activeTab === 'pending'
                      ? 'When you ask to join an approval meetup, it’ll show up here.'
                      : 'Closed meetups stay readable here so you can always revisit venue details and chat history.'}
              </Text>
              {activeTab === 'hosting' ? (
                <PillButton
                  label="Create meetup"
                  onPress={() => navigation.navigate('Create')}
                  style={{ marginTop: theme.spacing.sm, alignSelf: 'center' }}
                />
              ) : null}
              {activeTab === 'joined' ? (
                <PillButton
                  label="Explore Discover"
                  variant="secondary"
                  onPress={() => navigation.navigate('Discover')}
                  style={{ marginTop: theme.spacing.sm, alignSelf: 'center' }}
                />
              ) : null}
            </WarmCard>
          ) : (
            list.map((meetup) => {
              const pendingCount =
                activeTab === 'hosting' ? getPendingRequestCount(meetup.id) : 0;

              return (
                <View key={meetup.id}>
                  {/* Creator reconfirmation prompt for long-running meetups */}
                  {activeTab === 'hosting' && meetup.needs_reconfirmation ? (
                    <WarmCard
                      muted
                      style={{ marginBottom: theme.spacing.xs }}
                    >
                      <View style={styles.reconfirmRow}>
                        <Ionicons
                          name="notifications-outline"
                          size={20}
                          color={theme.colors.accent}
                          style={{ marginRight: 8, marginTop: 2 }}
                        />
                        <View style={styles.flex}>
                          <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                            Still planning “{meetup.title}”?
                          </Text>
                          <Text
                            style={[
                              theme.typography.caption,
                              { color: theme.colors.textSecondary, marginTop: 2 },
                            ]}
                          >
                            It’s been open a few days. We won’t close it automatically.
                          </Text>
                          <View style={styles.reconfirmActions}>
                            <PillButton
                              label="Keep active"
                              variant="secondary"
                              onPress={() => confirmMeetup(meetup.id)}
                            />
                            <PillButton
                              label="Close"
                              variant="outline"
                              onPress={() => closeMeetup(meetup.id)}
                            />
                          </View>
                        </View>
                      </View>
                    </WarmCard>
                  ) : null}

                  <MeetupCard
                    meetup={meetup}
                    pendingRequestCount={pendingCount}
                    onPress={() => openMeetup(meetup.id, meetup.membership_status)}
                  />
                </View>
              );
            })
          )}
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  scroll: { paddingBottom: 32 },
  tabScroll: {
    paddingVertical: 4,
  },
  tabBar: {
    flexDirection: 'row',
    gap: 8,
  },
  tabChip: {
    borderWidth: 1.5,
    paddingHorizontal: 16,
    justifyContent: 'center',
    alignItems: 'center',
  },
  emptyCard: {
    alignItems: 'center',
    paddingVertical: 28,
    paddingHorizontal: 20,
  },
  reconfirmRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
  },
  reconfirmActions: {
    flexDirection: 'row',
    gap: 8,
    marginTop: 10,
    flexWrap: 'wrap',
  },
});
