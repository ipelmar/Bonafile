import { isPrivateProject, privateLabel } from '../utils/privateProjects';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { useWallet } from '../utils/WalletContext';
import { motion, useReducedMotion } from 'framer-motion';
import HomeSvg from '../assets/home.svg?react';
import AddressAvatar from '../components/AddressAvatar';
import PixelIcon from '../components/PixelIcon';
import { pixelMotion } from '../components/PixelUI';
import HelpButton from '../components/HelpButton';
import { localAPI } from '../utils/localAPI';
import { canonicalAddress, formatAddress } from '../utils/formatAddress';
import { VOTING_POWER_PERCENT_SCALE } from '../utils/constants';

const emptyProfile = { bio: '', banner: '' };

function bigIntValue(value) {
    try { return BigInt(value?.toString?.() ?? value ?? 0); } catch (_) { return 0n; }
}

function profileKey(address) {
    return `bonafile:profile:${address.toLowerCase()}`;
}

function safeBannerURL(value) {
    const candidate = value.trim();
    if (!candidate) return '';
    if (/^data:image\/(png|jpeg|webp|gif);base64,/i.test(candidate) && candidate.length <= 1_500_000) return candidate;
    try {
        const parsed = new URL(candidate);
        return ['https:', 'http:'].includes(parsed.protocol) ? parsed.href : '';
    } catch (_) {
        return '';
    }
}

const AccountPage = () => {
    const [projects, setProjects] = useState([]);
    const [activityLoading, setActivityLoading] = useState(true);
    const [activityError, setActivityError] = useState('');
    const [profile, setProfile] = useState(emptyProfile);
    const [draft, setDraft] = useState(emptyProfile);
    const [editing, setEditing] = useState(false);
    const [profileError, setProfileError] = useState('');
    const [nodeInfo, setNodeInfo] = useState({ nodeId: '', ipfsOnline: false, seededProjects: [] });
    const [nodeInfoLoading, setNodeInfoLoading] = useState(true);
    const [localProjectNames, setLocalProjectNames] = useState([]);
    const navigate = useNavigate();
    const { accountAddress } = useParams();
    const { contract, account } = useWallet();
    const reduceMotion = useReducedMotion();
    const isOwnProfile = Boolean(account && accountAddress && account.toLowerCase() === accountAddress.toLowerCase());
    const normalizedAddress = useMemo(() => canonicalAddress(accountAddress), [accountAddress]);
    const shortAddress = useMemo(() => formatAddress(normalizedAddress, 6, 4).replace('...', '…'), [normalizedAddress]);
    const summary = useMemo(() => projects.reduce((result, item) => ({
        commits: result.commits + item.commits,
    }), { commits: 0 }), [projects]);
    const seededNames = useMemo(() => new Set(nodeInfo.seededProjects.map(name => name.toLowerCase())), [nodeInfo.seededProjects]);
    const checkoutNames = useMemo(() => new Set(localProjectNames.map(name => name.toLowerCase())), [localProjectNames]);

    const getRecentActivity = useCallback(async () => {
        setActivityLoading(true);
        setActivityError('');
        if (!contract || !accountAddress) {
            setProjects([]);
            setActivityLoading(false);
            setActivityError('Connect a wallet to load on-chain activity.');
            return;
        }
        try {
            const projectNames = await contract.getLastProjects();
            const activity = await Promise.all(Array.from(projectNames).map(async projectName => {
                try {
                    const [changesResult, participantsResult, balanceResult, totalResult] = await Promise.allSettled([
                        contract.getChangesOrProposals(projectName, true),
                        contract.getParticipants(projectName),
                        typeof contract.getBalance === 'function' ? contract.getBalance(accountAddress, projectName) : Promise.reject(new Error('Voting balances unavailable')),
                        typeof contract.getTotalTokens === 'function' ? contract.getTotalTokens(projectName) : Promise.reject(new Error('Voting totals unavailable')),
                    ]);
                    const changes = changesResult.status === 'fulfilled' ? Array.from(changesResult.value) : [];
                    const participants = participantsResult.status === 'fulfilled' ? Array.from(participantsResult.value) : [];
                    const makers = await Promise.all(changes.map(async cid => {
                        try { return await contract.getChangeMaker(projectName, cid); } catch (_) { return ''; }
                    }));
                    const commits = makers.filter(address => address && address.toLowerCase() === accountAddress.toLowerCase()).length;
                    const member = participants.some(address => address.toLowerCase() === accountAddress.toLowerCase());
                    const balance = balanceResult.status === 'fulfilled' ? bigIntValue(balanceResult.value) : 0n;
                    const total = totalResult.status === 'fulfilled' ? bigIntValue(totalResult.value) : 0n;
                    if (!member && commits === 0 && balance === 0n) return null;
                    const votingPower = balanceResult.status === 'fulfilled' && totalResult.status === 'fulfilled'
                        ? total > 0n ? Number((balance * VOTING_POWER_PERCENT_SCALE) / total) / 100 : 0
                        : null;
                    return { name: projectName, participants: participants.length, commits, balance: balance.toString(), votingPower };
                } catch (_) {
                    return null;
                }
            }));
            setProjects(activity.filter(Boolean));
        } catch (error) {
            console.error('Could not load account activity:', error);
            setActivityError('Could not load on-chain activity. Check the wallet network and try again.');
        } finally {
            setActivityLoading(false);
        }
    }, [accountAddress, contract]);

    useEffect(() => {
        if (!accountAddress) return;
        if (!isOwnProfile) {
            setProfile(emptyProfile);
            setDraft(emptyProfile);
            return;
        }
        try {
            const saved = JSON.parse(localStorage.getItem(profileKey(accountAddress)) || '{}');
            const loaded = {
                bio: typeof saved.bio === 'string' ? saved.bio.slice(0, 280) : '',
                banner: typeof saved.banner === 'string' ? safeBannerURL(saved.banner) : '',
            };
            setProfile(loaded);
            setDraft(loaded);
        } catch (_) {
            setProfile(emptyProfile);
            setDraft(emptyProfile);
        }
    }, [accountAddress, isOwnProfile]);

    useEffect(() => { getRecentActivity(); }, [getRecentActivity]);

    useEffect(() => {
        let active = true;
        if (!isOwnProfile) {
            setNodeInfo({ nodeId: '', ipfsOnline: false, seededProjects: [] });
            setLocalProjectNames([]);
            setNodeInfoLoading(false);
            return () => { active = false; };
        }
        setNodeInfoLoading(true);
        localAPI('getLocalNodeInfo').then(result => {
            if (!active) return;
            setNodeInfo({
                nodeId: result.nodeId || '',
                ipfsOnline: Boolean(result.ipfsOnline),
                seededProjects: Array.isArray(result.seededProjects) ? result.seededProjects : [],
            });
        }).catch(() => {
            if (active) setNodeInfo({ nodeId: '', ipfsOnline: false, seededProjects: [] });
        }).finally(() => {
            if (active) setNodeInfoLoading(false);
        });
        localAPI('getLocalProjects').then(result => {
            if (active && Array.isArray(result.projects)) setLocalProjectNames(result.projects);
        }).catch(() => {
            if (active) setLocalProjectNames([]);
        });
        return () => { active = false; };
    }, [isOwnProfile]);

    const startEditing = () => {
        setDraft(profile);
        setProfileError('');
        setEditing(true);
    };

    const saveProfile = event => {
        event.preventDefault();
        const banner = safeBannerURL(draft.banner);
        if (draft.banner.trim() && !banner) {
            setProfileError('Use a valid http or https image URL for the banner.');
            return;
        }
        const saved = { bio: draft.bio.trim().slice(0, 280), banner };
        try {
            localStorage.setItem(profileKey(accountAddress), JSON.stringify(saved));
            setProfile(saved);
            setDraft(saved);
            setProfileError('');
            setEditing(false);
        } catch (_) {
            setProfileError('Could not save this profile in the browser.');
        }
    };

    const loadBannerFile = event => {
        const file = event.target.files?.[0];
        event.target.value = '';
        if (!file) return;
        if (!['image/png', 'image/jpeg', 'image/webp', 'image/gif'].includes(file.type)) {
            setProfileError('Choose a PNG, JPEG, WebP, or GIF image.');
            return;
        }
        if (file.size > 1_000_000) {
            setProfileError('Choose a banner image smaller than 1 MB.');
            return;
        }
        const reader = new FileReader();
        reader.onload = () => {
            setDraft(current => ({ ...current, banner: String(reader.result || '') }));
            setProfileError('');
        };
        reader.onerror = () => setProfileError('Could not read that image.');
        reader.readAsDataURL(file);
    };

    const cancelEditing = () => {
        setDraft(profile);
        setProfileError('');
        setEditing(false);
    };

    const pageMotion = reduceMotion ? {} : {
        initial: { opacity: 0, y: 8 },
        animate: { opacity: 1, y: 0 },
        transition: { duration: 0.22, ease: 'easeOut' },
    };

    return (
        <div className='background account-background'>
            <motion.main className='DistributionAndDev account-workspace' {...pageMotion}>
                <div className='accountDiv'>
                    <motion.section className='account-banner-card' style={profile.banner ? { backgroundImage: `linear-gradient(90deg, #171b19bb, #171b1930), url("${profile.banner}")` } : undefined}
                        {...(reduceMotion ? {} : { initial: { opacity: 0, y: 7 }, animate: { opacity: 1, y: 0 }, transition: { duration: 0.2 } })}>
                        {!profile.banner && <span className='account-banner-grid' />}
                        <span className='account-banner-label'>BONAFILE CONTRIBUTOR</span>
                        {isOwnProfile && !editing && <button type='button' className='account-edit-button' onClick={startEditing}><PixelIcon name='edit' size={15} /> Edit profile</button>}
                    </motion.section>

                    <motion.section className='account-identity-card account-mini-card' {...(reduceMotion ? {} : { initial: { opacity: 0, y: 7 }, animate: { opacity: 1, y: 0 }, transition: { duration: 0.2, delay: 0.025 } })}>
                        <AddressAvatar address={normalizedAddress} size={64} />
                        <div className='account-identity-copy'>
                            <span className='account-identity-label'>WALLET ADDRESS</span>
                            <h1 title={normalizedAddress}>{shortAddress}</h1>
                            <code className='account-full-address'>{normalizedAddress}</code>
                        </div>
                    </motion.section>

                    {editing ? (
                        <form className='account-profile-form' onSubmit={saveProfile}>
                            <label className='account-mini-card'>Banner image URL
                                <input type='url' value={draft.banner.startsWith('data:image/') ? '' : draft.banner} placeholder='https://…' maxLength={2048}
                                    onChange={event => setDraft(current => ({ ...current, banner: event.target.value }))} />
                                <span className='account-banner-upload'>Or choose an image <input type='file' accept='image/png,image/jpeg,image/webp,image/gif' onChange={loadBannerFile} /></span>
                            </label>
                            <label className='account-mini-card'>Bio <small>{draft.bio.length}/280</small>
                                <textarea value={draft.bio} maxLength={280} rows={3} placeholder='A little about you…'
                                    onChange={event => setDraft(current => ({ ...current, bio: event.target.value }))} />
                            </label>
                            <div className='account-form-footer'>
                                <small className='account-profile-storage'>Saved in this browser</small>
                                {profileError && <p className='account-profile-error' role='alert'>{profileError}</p>}
                                <button type='button' className='account-secondary-button' onClick={cancelEditing}>Cancel</button>
                                <button type='submit' className='account-save-button'>Save</button>
                            </div>
                        </form>
                    ) : (
                        <motion.section className='account-bio-card account-mini-card' {...(reduceMotion ? {} : { initial: { opacity: 0, y: 7 }, animate: { opacity: 1, y: 0 }, transition: { duration: 0.2, delay: 0.05 } })}>
                            <h2><PixelIcon name='person' size={16} /> About</h2>
                            <p>{profile.bio || (isOwnProfile ? 'Add a short bio to your profile.' : 'No bio added yet.')}</p>
                        </motion.section>
                    )}

                    <nav className='account-nav-actions'>
                        <motion.button type='button' aria-label='Back to projects' whileTap={{ scale: 0.97 }} whileHover={{ y: -2 }} transition={pixelMotion} onClick={() => navigate('/')} className='projectHeaderAccount'>
                            <HomeSvg width={20} height={20} /><span>Projects</span>
                        </motion.button>
                        <HelpButton />
                    </nav>

                    <section className='account-stats-grid'>
                        <div className='account-stat-card'><small>PROJECTS</small><strong>{activityLoading || activityError ? '—' : projects.length}</strong></div>
                        <div className='account-stat-card'><small>COMMITS</small><strong>{activityLoading || activityError ? '—' : summary.commits}</strong></div>
                        {isOwnProfile && <div className='account-stat-card'><small>CHECKOUTS HERE</small><strong>{nodeInfoLoading ? '—' : localProjectNames.length}</strong></div>}
                        {isOwnProfile && <div className='account-stat-card'><small>SEEDED HERE</small><strong>{nodeInfoLoading ? '—' : nodeInfo.seededProjects.length}</strong></div>}
                    </section>

                    <section className='account-projects-section'>
                        <header className='account-projects-heading'>
                            <h2><PixelIcon name='folder' size={19} /> Projects</h2>
                            <span>{projects.length} repositories</span>
                        </header>
                        {activityLoading ? (
                            <div className='account-activity-empty account-empty-card'><span className='account-loading-mark' /> Loading project data</div>
                        ) : activityError ? (
                            <p className='account-activity-empty account-empty-card'>{activityError}</p>
                        ) : projects.length ? (
                            <div className='projectsBoxesAccount'>
                                {projects.map((project, index) => (
                                    <motion.button type='button' onClick={() => navigate(`/project/${encodeURIComponent(project.name)}`)} key={project.name} className='projectBoxAccount'
                                        initial={reduceMotion ? false : { opacity: 0, y: 5 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.16, delay: reduceMotion ? 0 : Math.min(index * 0.035, 0.2) }}
                                        whileHover={reduceMotion ? undefined : { y: -2, transition: pixelMotion }} whileTap={reduceMotion ? undefined : { y: 0, scale: 0.97, transition: pixelMotion }}>
                                        <span className='account-project-title'><PixelIcon name='folder' size={17} /><strong title={project.name}>{privateLabel(project.name)}{isPrivateProject(project.name) && <> · Private</>}</strong></span>
                                        <span className='account-project-metrics'>
                                            <span><small>VOTING POWER</small><strong>{project.votingPower === null ? '—' : `${project.votingPower.toFixed(2)}%`}</strong></span>
                                            <span><small>COMMITS</small><strong>{project.commits}</strong></span>
                                            <span><small>MEMBERS</small><strong>{project.participants}</strong></span>
                                        </span>
                                        {isOwnProfile && (checkoutNames.has(project.name.toLowerCase()) || seededNames.has(project.name.toLowerCase())) && <span className='account-project-local-state'>{seededNames.has(project.name.toLowerCase()) ? 'Seeding on this node' : 'Checked out on this device'}</span>}
                                    </motion.button>
                                ))}
                            </div>
                        ) : (
                            <p className='account-activity-empty account-empty-card'>No project activity yet.</p>
                        )}
                    </section>

                    {isOwnProfile && <section className='account-node-section'>
                        <header className='account-projects-heading'><h2><PixelIcon name='sparkle' size={18} /> Your local node</h2><span>Visible to you on this device</span></header>
                        <div className='account-node-grid'>
                            <div className='account-node-card'><small>NODE ID</small><code title={nodeInfo.nodeId}>{nodeInfoLoading ? 'Checking…' : nodeInfo.nodeId || 'Node unavailable'}</code></div>
                            <div className='account-node-card'><small>IPFS STATUS</small><strong className={nodeInfo.ipfsOnline ? 'account-node-online' : ''}>{nodeInfoLoading ? 'Checking…' : nodeInfo.ipfsOnline ? 'Online' : 'Offline'}</strong></div>
                            <div className='account-node-seeds'>
                                <small>SEEDING ON THIS NODE</small>
                                <div>{nodeInfoLoading ? <span>Checking local services…</span> : nodeInfo.seededProjects.length
                                    ? nodeInfo.seededProjects.map(name => <button type='button' key={name} onClick={() => navigate(`/project/${encodeURIComponent(name)}`)}>{name}</button>)
                                    : <span>No projects are being seeded here.</span>}</div>
                            </div>
                        </div>
                    </section>}
                </div>
            </motion.main>
        </div>
    );
};

export default AccountPage;
