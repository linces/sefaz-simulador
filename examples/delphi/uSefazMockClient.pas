unit uSefazMockClient;

{
  Pure Delphi example (System.Net.HttpClient, zero third-party/paid components)
  calling the local SEFAZ Drop-In Mock Server (SOAP 1.2).
}

interface

uses
  System.SysUtils,
  System.Classes,
  System.Net.HttpClient,
  System.Net.URLClient;

function ConsultarStatusServicoMock(
  const ABaseUrl: string = 'http://127.0.0.1:8099';
  const ACUF: string = '31';
  const AMockCStat: string = '';
  const AProfile: string = 'sefaz'
): string;

implementation

function ConsultarStatusServicoMock(
  const ABaseUrl: string;
  const ACUF: string;
  const AMockCStat: string;
  const AProfile: string
): string;
var
  Client: THTTPClient;
  Body: TStringStream;
  Headers: TNetHeaders;
  Resp: IHTTPResponse;
  Envelope: string;
begin
  Envelope :=
    '<?xml version="1.0" encoding="utf-8"?>' +
    '<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">' +
      '<soap12:Body>' +
        '<consStatServ versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">' +
          '<tpAmb>2</tpAmb>' +
          '<cUF>' + ACUF + '</cUF>' +
          '<xServ>STATUS</xServ>' +
        '</consStatServ>' +
      '</soap12:Body>' +
    '</soap12:Envelope>';

  Client := THTTPClient.Create;
  Body := TStringStream.Create(Envelope, TEncoding.UTF8);
  try
    SetLength(Headers, 2);
    Headers[0] := TNameValuePair.Create('Content-Type', 'application/soap+xml; charset=utf-8');
    Headers[1] := TNameValuePair.Create('X-Mock-Profile', AProfile);

    if AMockCStat <> '' then
    begin
      SetLength(Headers, 3);
      Headers[2] := TNameValuePair.Create('X-Mock-CStat', AMockCStat);
    end;

    Resp := Client.Post(ABaseUrl + '/ws/NFeStatusServico4', Body, nil, Headers);
    Result := Resp.ContentAsString(TEncoding.UTF8);
  finally
    Body.Free;
    Client.Free;
  end;
end;

end.
