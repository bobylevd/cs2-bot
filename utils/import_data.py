# import_data.py

import json
from datetime import datetime
from services import crud, schemas
from database.database import SessionLocal


def import_match_data(match_data):
    """
    Imports match data and associated player stats into the database via direct function calls.
    """
    # Create a new database session
    db = SessionLocal()

    # Extract match information
    date_time = match_data.get("date_time", datetime.now())
    map_name = match_data.get("map_name", "unknown")
    team1 = match_data.get("team1", {})
    team2 = match_data.get("team2", {})
    winner = match_data.get("winner", "draw")

    # Validate winner
    valid_winners = ['TERRORIST', 'COUNTER_TERRORIST', 'draw']
    if winner not in valid_winners:
        print(f"Invalid winner '{winner}'. Must be one of {valid_winners}.")
        db.close()
        return

    # Create match entry
    match_create = schemas.MatchCreate(
        date_time=date_time,
        map_name=map_name,
        team1_name=team1.get('name', 'Team1'),
        team2_name=team2.get('name', 'Team2'),
        team1_score=team1.get('score', 0),
        team2_score=team2.get('score', 0),
        winner=winner
    )
    try:
        match = crud.create_match(db=db, match=match_create)
    except Exception as e:
        print(f"Failed to create match: {e}")
        db.close()
        return

    match_id = match.id

    # Function to import players
    def import_players(team_players):
        for player_stats in team_players:
            # Ensure 'steamid' is a string
            steamid = str(player_stats.get("steamid", ""))
            if not steamid:
                print(f"Skipping player with missing steamid: {player_stats.get('player_name')}")
                continue

            # Check if player exists
            player = crud.get_player_by_steamid(db=db, steamid=steamid)
            if not player:
                # Create player
                player_data = schemas.PlayerCreate(
                    steamid=steamid,
                    username=player_stats.get("player_name", "Unknown"),
                    mmr=1000,  # Default MMR
                    role="rifler",
                    discord_id=None,
                    discord_name=None
                )
                try:
                    player = crud.create_player(db=db, player=player_data)
                except Exception as e:
                    print(f"Failed to create player: {e}")
                    continue

            # Create player match stats
            stats_data = schemas.PlayerMatchStatsCreate(
                match_id=match_id,
                player_id=player.id,
                team=player_stats.get("team_name", "UNKNOWN"),
                kills_total=player_stats.get("kills_total", 0),
                deaths_total=player_stats.get("deaths_total", 0),
                assists_total=player_stats.get("assists_total", 0),
                alive_time_total=player_stats.get("alive_time_total", 0),
                headshot_kills_total=player_stats.get("headshot_kills_total", 0),
                utility_damage_total=player_stats.get("utility_damage_total", 0),
                enemies_flashed_total=player_stats.get("enemies_flashed_total", 0),
                ace_rounds_total=player_stats.get("ace_rounds_total", 0),
                four_k_rounds_total=player_stats.get("4k_rounds_total", 0),
                three_k_rounds_total=player_stats.get("3k_rounds_total", 0),
                score=player_stats.get("score", 0),
                mvps=player_stats.get("mvps", 0),
                rounds_won=player_stats.get("rounds_won", 0),
                rounds_lost=player_stats.get("rounds_lost", 0),
                damage_total=player_stats.get("damage_total", 0)
            )
            try:
                crud.create_player_match_stats(db=db, stats=stats_data)
                print(f"Successfully imported stats for player {player.username} in match {match_id}")
            except Exception as e:
                print(f"Failed to import stats: {e}")

    # Import players from both teams
    import_players(team1.get('players', []))
    import_players(team2.get('players', []))

    db.close()


if __name__ == "__main__":
    input_file = "utils/demo.json"
    with open(input_file, 'r') as f:
        match_data = json.load(f)

    for match in match_data:
        import_match_data(match)
