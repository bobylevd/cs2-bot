from pydantic import BaseModel
from typing import List, Optional
from datetime import datetime


class PlayerBase(BaseModel):
    steamid: Optional[str] = None
    username: str
    mmr: Optional[int] = 0
    role: Optional[str] = None
    discord_id: Optional[str] = None
    discord_name: Optional[str] = None
    core_member: Optional[bool] = False


class PlayerCreate(PlayerBase):
    pass


class Player(PlayerBase):
    id: int

    class Config:
        from_attributes = True


class MatchBase(BaseModel):
    date_time: datetime
    map_name: Optional[str] = None
    team1_name: str
    team2_name: str
    team1_score: int
    team2_score: int
    winner: str
    team_results: str


class MatchCreate(MatchBase):
    pass


class Match(MatchBase):
    id: int

    class Config:
        from_attributes = True


class PlayerMatchStatsBase(BaseModel):
    match_id: int
    player_id: int
    team: str
    kills_total: int
    deaths_total: int
    assists_total: int
    damage_total: int
    alive_time_total: int
    headshot_kills_total: int
    utility_damage_total: int
    enemies_flashed_total: int
    ace_rounds_total: int
    four_k_rounds_total: int
    three_k_rounds_total: int
    score: int
    mvps: int
    rounds_won: int
    rounds_lost: int


class PlayerMatchStatsCreate(PlayerMatchStatsBase):
    pass


class PlayerMatchStats(PlayerMatchStatsBase):
    id: int

    class Config:
        from_attributes = True
