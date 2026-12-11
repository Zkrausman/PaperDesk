export type MuseumCatalogLabel = {id:string;title:string;artist:string};
export type MuseumWorkOption = {value:string;label:string};

const legacyMuseumWorkAliases:Record<string,string>={"ursa-major":"blaeu-globe","leo-major":"emmoser-globe"};

export function legacyMuseumWorkOption(workID:string,catalog:readonly MuseumCatalogLabel[]|undefined):MuseumWorkOption|null{
  const replacementID=legacyMuseumWorkAliases[workID];
  if(!replacementID)return null;
  const replacement=catalog?.find(work=>work.id===replacementID);
  return {value:workID,label:replacement?`Legacy saved selection · ${replacement.artist} · ${replacement.title}`:"Legacy saved selection · replacement globe"};
}
